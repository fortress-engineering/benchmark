package finance

import (
	"testing"

	"network/wire"
)

func pendingWire(t *testing.T) *authority {
	charter := newRegistry(t)
	charter.commit(
		wire.Command{Op: "company", ID: "B", Actor: "owner", Kind: "EUR"},
		wire.Command{Op: "branch", ID: "y", Ref: "B", Actor: "s", Amount: 100},
		wire.Command{Op: "grant", ID: "dest", Ref: "y", Key: "s", Actor: "q", Amount: 100, Day: 3, Kind: "receive"},
	)
	a := &authority{t: t, handle: Treasury}
	a.call = func(service string, c wire.Command) wire.Result {
		if service != "charter" {
			t.Fatalf("unexpected service %q", service)
		}
		var reply wire.Result
		charter.snapshot, reply = Charter(charter.snapshot, c, nil)
		return reply
	}
	a.commit(
		wire.Command{Op: "pocket", ID: "one", Ref: "x", Kind: "bank"},
		wire.Command{Op: "pocket", ID: "two", Ref: "y", Kind: "bank"},
		wire.Command{Op: "deposit", ID: "w", Ref: "one", Amount: 200},
		wire.Command{Op: "corridor", ID: "r", Ref: "one", Key: "two", Amount: 120, Tax: 250},
		wire.Command{Op: "draft", ID: "w", Ref: "r", Amount: 100, Day: 1, Actor: "maker"},
		wire.Command{Op: "amend", ID: "r", Amount: 120, Tax: 0},
		wire.Command{Op: "reserve", ID: "w", Actor: "p", Key: "root"},
		wire.Command{Op: "advance", Day: 2},
		wire.Command{Op: "suspend", ID: "one"},
		wire.Command{Op: "stop", ID: "r"},
	)
	a.check(wire.Command{Op: "amend", ID: "r", Amount: 99}, "exposure", nil)
	a.read("position", "one", "x:A:bank:suspended:200:103:0:0:97")
	a.read("position", "two", "y:B:bank:open:0:0:100:0:0")
	a.commit(wire.Command{Op: "approve", ID: "w"}, wire.Command{Op: "submit", ID: "w"})
	charter.check(wire.Command{Op: "receipt", Key: "treasury", ID: "w"}, "ok", map[string]string{"w": "root:x:p:release:100:1"})
	return a
}

func board(t *testing.T, a *authority, op string, reply wire.Result) {
	t.Helper()
	request := wire.Command{Op: op, ID: "w"}
	if op != "record" {
		request.Ref, request.Key, request.Kind = "one", "two", "bank"
		request.Amount, request.Tax = 100, 3
	}
	calls := 0
	a.call = func(service string, c wire.Command) wire.Result {
		calls++
		if service != "switchboard" || c != request {
			t.Fatalf("unexpected %s request %+v, want %+v", service, c, request)
		}
		return reply
	}
	t.Cleanup(func() {
		if calls != 1 {
			t.Errorf("switchboard %s called %d times", op, calls)
		}
	})
}

func TestUncertainCommitAndCompensation(t *testing.T) {
	a := pendingWire(t)
	board(t, a, "commit", wire.Result{Code: "lost"})
	a.check(wire.Command{Op: "transmit", ID: "w"}, "deferred", nil)
	board(t, a, "record", wire.Result{Code: "ok", Rows: map[string]string{"w": "one:two:bank:100:3:committed"}})
	a.read("reconcile", "w", "committed")
	board(t, a, "find", wire.Result{Code: "ok"})
	a.commit(wire.Command{Op: "locate", ID: "w"}, wire.Command{Op: "settle", ID: "w"})
	a.check(wire.Command{Op: "balance"}, "ok", map[string]string{"A": "97:0:0:0", "B": "100:0:0:100"})
	a.commit(wire.Command{Op: "dispute", ID: "w", Actor: "q"}, wire.Command{Op: "recall", ID: "w"})
	board(t, a, "reverse", wire.Result{Code: "lost"})
	a.check(wire.Command{Op: "compensate", ID: "w"}, "deferred", nil)
	board(t, a, "record", wire.Result{Code: "ok", Rows: map[string]string{"w": "one:two:bank:100:3:reversed"}})
	a.read("reconcile", "w", "reversed")
	board(t, a, "reverse", wire.Result{Code: "ok"})
	a.commit(wire.Command{Op: "compensate", ID: "w"})
	a.check(wire.Command{Op: "balance"}, "ok", map[string]string{"A": "197:0:0:0", "B": "0:0:0:0"})
	a.read("route", "r", "one:two:120:0:stopped:0:3")
}

func TestLostAcceptanceBindsActor(t *testing.T) {
	a := pendingWire(t)
	charter := a.call
	board(t, a, "commit", wire.Result{Code: "ok"})
	a.commit(wire.Command{Op: "transmit", ID: "w"}, wire.Command{Op: "settle", ID: "w"})
	accept := wire.Command{Op: "accept", ID: "w", Key: "dest", Actor: "q"}
	a.call = func(service string, c wire.Command) wire.Result {
		if c.ID != "a/w" || charter(service, c).Code != "ok" {
			t.Fatalf("unexpected acceptance %+v", c)
		}
		return wire.Result{Code: "lost"}
	}
	a.check(accept, "deferred", nil)
	a.read("position", "two", "y:B:bank:open:100:0:0:100:0")
	a.call = charter
	a.check(wire.Command{Op: "accept", ID: "w", Key: "dest", Actor: "other"}, "disputed", nil)
	a.commit(accept)
	a.read("position", "two", "y:B:bank:open:100:0:0:0:100")
}

func TestRejectionReleasesExposure(t *testing.T) {
	a := pendingWire(t)
	board(t, a, "record", wire.Result{Code: "missing"})
	a.read("reconcile", "w", "absent")
	board(t, a, "find", wire.Result{Code: "unmatched"})
	a.check(wire.Command{Op: "locate", ID: "w"}, "unmatched", nil)
	board(t, a, "commit", wire.Result{Code: "rejected"})
	a.commit(wire.Command{Op: "transmit", ID: "w"})
	a.read("wire", "w", "r:100:3:1:maker:root:p:rejected")
	a.check(wire.Command{Op: "balance"}, "ok", map[string]string{"A": "200:0:0:0", "B": "0:0:0:0"})
	a.read("route", "r", "one:two:120:0:stopped:0:0")
	board(t, a, "record", wire.Result{Code: "ok", Rows: map[string]string{"w": "one:two:bank:100:0:rejected"}})
	a.check(wire.Command{Op: "reconcile", ID: "w"}, "mismatch", nil)
}

func TestCancelledAfterLostApproval(t *testing.T) {
	a := pendingWire(t)
	a.commit(wire.Command{Op: "start", ID: "r"}, wire.Command{Op: "reopen", ID: "one"},
		wire.Command{Op: "draft", ID: "z", Ref: "r", Actor: "maker", Amount: 20, Day: 2},
		wire.Command{Op: "reserve", ID: "z", Actor: "p", Key: "root"})
	charter := a.call
	a.call = func(service string, c wire.Command) wire.Result {
		if charter(service, c).Code != "ok" {
			t.Fatal("expected approval to succeed")
		}
		return wire.Result{Code: "lost"}
	}
	a.check(wire.Command{Op: "approve", ID: "z"}, "deferred", nil)
	a.call = nil
	a.commit(wire.Command{Op: "cancel", ID: "z"})
	a.read("route", "r", "one:two:120:0:active:100:0")
	a.check(wire.Command{Op: "balance"}, "ok", map[string]string{"A": "200:103:0:0", "B": "0:0:100:0"})
	receipt := charter("charter", wire.Command{Op: "receipt", ID: "z", Key: "treasury"})
	if receipt.Rows["z"] != "root:x:p:release:20:1" {
		t.Fatalf("unexpected receipt %#v", receipt)
	}
}
