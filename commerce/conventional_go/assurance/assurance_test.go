package assurance

import (
	"bytes"
	"testing"

	"network/wire"
)

type command = wire.Command

type fixture struct {
	t     *testing.T
	state []byte
}

func (f *fixture) run(c command, want string, call wire.Call) map[string]string {
	f.t.Helper()
	next, r := Handle(f.state, c, call)
	if r.Code != want {
		f.t.Fatalf("%+v got %+v, want %s", c, r, want)
	}
	if (want != "ok" || r.Rows != nil) && !bytes.Equal(next, f.state) {
		f.t.Fatalf("%+v changed snapshot", c)
	}
	f.state = next
	return r.Rows
}

func (f *fixture) ok(c command) {
	f.t.Helper()
	if f.run(c, "ok", nil) != nil {
		f.t.Fatalf("%+v returned rows", c)
	}
}

func (f *fixture) check(c command, want string) {
	f.t.Helper()
	if rows := f.run(c, "ok", nil); len(rows) != 1 || rows[c.ID] != want {
		f.t.Fatalf("%+v got %v, want %s", c, rows, want)
	}
}

func (f *fixture) peer(c command, service string, req command, reply wire.Result, want string) {
	f.t.Helper()
	calls := 0
	f.run(c, want, func(to string, got command) wire.Result {
		calls++
		if to != service || got != req {
			f.t.Fatalf("%s %+v, want %s %+v", to, got, service, req)
		}
		return reply
	})
	if calls != 1 {
		f.t.Fatalf("%+v made %d calls", c, calls)
	}
}

func (f *fixture) recover(c command, to string, req command, replay string) {
	f.t.Helper()
	f.peer(c, to, req, result("offline"), "deferred")
	f.peer(c, to, req, result("lost"), "deferred")
	f.peer(c, to, req, result(replay), "ok")
	f.ok(c)
}

func active(t *testing.T, severity string) *fixture {
	f := &fixture{t: t}
	trace := wire.Result{Code: "ok", Rows: map[string]string{
		"A": "X:7:stocked:2:2", "B": "X:3:released:3:0", "C": "Y:8:stocked:6:6",
	}}
	c := command{Op: "incident", ID: "I", Ref: "lot", Actor: "reporter", Kind: severity, SKU: "X"}
	f.peer(c, "plant", command{Op: "trace", ID: "lot"}, trace, "ok")
	c.ID = "another"
	f.run(c, "duplicate", nil)
	f.ok(command{Op: "authorize", ID: "I", Actor: "coord", Amount: 100, Day: 4})
	f.peer(command{Op: "alert", ID: "A", Ref: "I", Key: "R"}, "service", command{Op: "bulletin", ID: "R"}, row("R", "X:S:4:active:0"), "ok")
	return f
}

func (f *fixture) candidate(id, sku string) {
	f.t.Helper()
	f.peer(command{Op: "notice", ID: id, Ref: "A", Key: id}, "service", command{Op: "device", ID: id}, row(id, "S~sale:P:owner:1:7:active:0:80:-"), "ok")
	f.peer(command{Op: "screen", ID: id}, "sales", command{Op: "progress", ID: "sale"}, row("sale", "O:agent:exported:picker:1:1:-"), "ok")
	f.peer(command{Op: "identify", ID: id}, "sales", command{Op: "offer", ID: "O"}, row("O", "buyer:"+sku+":S:2:T:-:-:1:0:0:1:FX:1:3:won"), "ok")
}

func TestFrozenScopeAndCustodyRecovery(t *testing.T) {
	f := active(t, "critical")
	scope := f.run(command{Op: "scope", ID: "I"}, "ok", nil)
	if len(scope) != 2 || scope["A"] != "7:stocked:2:2" || scope["B"] != "3:released:3:0" {
		t.Fatal(scope)
	}
	f.candidate("wrong", "Y")
	f.check(command{Op: "noticeview", ID: "wrong"}, "A:wrong:owner:sale:O:excluded:0:-:0")
	f.run(command{Op: "notice", ID: "new", Ref: "A", Key: "wrong"}, "duplicate", nil)
	f.ok(command{Op: "hold", ID: "H", Ref: "I", Site: "W", Units: 2})
	f.check(command{Op: "compliance", ID: "I"}, "2:0:2:0:0:0:0:0:0")
	f.recover(command{Op: "isolate", ID: "H"}, "warehouse", command{Op: "reserve", ID: "Q~H", Site: "W", SKU: "X", Units: 2}, "duplicate")
	f.run(command{Op: "grade", ID: "H", Actor: "inspector", Kind: "release"}, "invalid", nil)
	f.ok(command{Op: "grade", ID: "H", Actor: "inspector", Kind: "destroy"})
	f.recover(command{Op: "dispose", ID: "H"}, "warehouse", command{Op: "dispatch", ID: "Q~H"}, "conflict")
	f.run(command{Op: "notice", ID: "N", Ref: "A", Key: "D"}, "excess", nil)
	f.check(command{Op: "compliance", ID: "I"}, "2:0:0:2:0:0:0:0:0")
	f.ok(command{Op: "close", ID: "I", Actor: "reviewer"})
}

func TestEscalationAndCriticalRelief(t *testing.T) {
	f := active(t, "critical")
	closeCase := command{Op: "close", ID: "I", Actor: "reviewer"}
	f.run(closeCase, "incomplete", nil)
	f.candidate("D", "X")
	f.run(closeCase, "pending", nil)
	escalate := command{Op: "escalate", ID: "D", Actor: "coord"}
	f.ok(command{Op: "advance", Day: 4})
	f.run(escalate, "early", nil)
	f.ok(command{Op: "advance", Day: 6})
	f.ok(escalate)
	f.ok(command{Op: "acknowledge", ID: "D", Actor: "owner"})
	f.run(escalate, "duplicate", nil)
	f.ok(command{Op: "audit", ID: "open", Ref: "I"})
	f.peer(command{Op: "verify", ID: "D", Ref: "T"}, "service", command{Op: "case", ID: "T"}, row("T", "D:owner:S:2:R:1:closed:tech:visit:4"), "ok")
	f.check(command{Op: "compliance", ID: "I"}, "2:1:0:0:0:0:1:0:1")
	f.ok(command{Op: "hold", ID: "H", Ref: "I", Site: "W", Units: 1})
	f.peer(command{Op: "isolate", ID: "H"}, "warehouse", command{Op: "reserve", ID: "Q~H", Site: "W", SKU: "X", Units: 1}, result("ok"), "ok")
	f.ok(command{Op: "grade", ID: "H", Actor: "QA", Kind: "destroy"})
	f.peer(command{Op: "dispose", ID: "H"}, "warehouse", command{Op: "dispatch", ID: "Q~H"}, result("ok"), "ok")
	f.run(closeCase, "incomplete", nil)
	f.ok(command{Op: "audit", ID: "owed", Ref: "I"})
	f.ok(command{Op: "relief", ID: "G", Ref: "D", Actor: "coord", Amount: 60})
	f.run(closeCase, "pending", nil)
	f.run(command{Op: "approve", ID: "G", Actor: "owner"}, "forbidden", nil)
	f.ok(command{Op: "approve", ID: "G", Actor: "finance"})
	f.recover(command{Op: "issue", ID: "G"}, "merchant", command{Op: "payout", ID: "Q~G", Actor: "finance", Amount: 60}, "duplicate")
	f.run(closeCase, "pending", nil)
	settle := command{Op: "settle", ID: "G"}
	payment := command{Op: "payment", ID: "Q~G"}
	f.peer(settle, "merchant", payment, row("Q~G", "payout:-:60:0:ready:finance:bank:0:0"), "waiting")
	f.peer(settle, "merchant", payment, row("Q~G", "payout:-:61:0:settled:finance:bank:3:0"), "disputed")
	f.peer(settle, "merchant", payment, row("Q~G", "payout:-:60:0:settled:finance:bank:3:0"), "ok")
	f.ok(settle)
	f.ok(closeCase)
	f.check(command{Op: "grant", ID: "G"}, "D:60:paid:finance:3")
	f.check(command{Op: "cost", ID: "I"}, "0:0:0:60:0")
	f.check(command{Op: "case", ID: "I", Version: 1}, "lot:X:critical:reporter:closed:1")
	f.check(command{Op: "evidence", ID: "open", Version: 1}, "I:6:active:2:1:0:0:0:1:0:1:1")
	f.check(command{Op: "evidence", ID: "owed"}, "I:6:active:2:0:0:1:0:0:1:0:1:0:0:0:0:100")
}
