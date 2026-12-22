package finance

import (
	"bytes"
	"network/wire"
	"testing"
)

type history struct {
	t       *testing.T
	handle  wire.Handler
	payload []byte
	peer    wire.Call
}

func (h *history) run(c wire.Command, code string) map[string]string {
	h.t.Helper()
	old := bytes.Clone(h.payload)
	next, r := h.handle(h.payload, c, h.peer)
	if r.Code != code {
		h.t.Fatalf("%+v: got %+v, want %s", c, r, code)
	}
	if (code != "ok" || r.Rows != nil) && !bytes.Equal(next, old) {
		h.t.Fatalf("unexpected commit on %+v", c)
	}
	h.payload = next
	return r.Rows
}

func (h *history) commit(commands ...wire.Command) {
	h.t.Helper()
	for _, c := range commands {
		if rows := h.run(c, "ok"); rows != nil {
			h.t.Fatalf("%+v returned rows %v", c, rows)
		}
	}
}

func (h *history) check(op, id, want string) {
	h.t.Helper()
	rows := h.run(wire.Command{Op: op, ID: id}, "ok")
	if len(rows) != 1 || rows[id] != want {
		h.t.Fatalf("%s %s: got %v, want %q", op, id, rows, want)
	}
}

func TestDelegationAndMigration(t *testing.T) {
	h := history{t: t, handle: Charter}
	h.run(wire.Command{Op: "sponsor"}, "upgrade")
	root := wire.Command{Op: "sign", ID: "x", Key: "treasury", Site: "u", Ref: "g", Kind: "release", Amount: 20, Actor: "alice"}
	h.commit(wire.Command{Op: "company", ID: "c", Actor: "owner", Kind: "USD"},
		wire.Command{Op: "branch", ID: "u", Ref: "c", Actor: "boss", Amount: 50},
		wire.Command{Op: "grant", ID: "g", Ref: "u", Actor: "alice", Key: "boss", Kind: "release", Amount: 60, Day: 9},
		root, root)
	legacy := bytes.Clone(h.payload)
	if bytes.Contains(legacy, []byte(`"Count"`)) || !bytes.Contains(legacy, []byte(`"Grants"`)) {
		t.Fatal("wrong legacy grant shape")
	}
	h.check("permit", "g", "u:alice:release:60:9:active:20")
	h.commit(wire.Command{Op: "upgrade"})
	if !bytes.Contains(h.payload, []byte(`"Count":1`)) || bytes.Contains(h.payload, []byte(`"Grants"`)) {
		t.Fatal("missing migrated count")
	}
	h.check("permit", "g", "u:alice:release:60:9:active:20")
	h.check("terms", "g", "-:0:1:40")
	h.run(wire.Command{Op: "upgrade"}, "conflict")
	h.commit(wire.Command{Op: "sponsor", ID: "child", Ref: "g", Actor: "bob", Key: "alice", Amount: 55, Day: 3, Units: 1})
	child := wire.Command{Op: "sign", ID: "x", Key: "other", Site: "u", Ref: "child", Kind: "release", Amount: 41, Actor: "bob"}
	h.run(child, "budget")
	child.Amount = 40
	h.commit(child)
	second := child
	second.ID = "second"
	h.run(second, "quota")
	h.check("terms", "g", "-:0:2:0")
	h.check("terms", "child", "g:1:1:15")
	h.check("usage", "u", "2:60:2")
	audit := h.run(wire.Command{Op: "audit", ID: "g"}, "ok")
	if len(audit) != 2 || audit["other/x"] != "child:40:1" || audit["treasury/x"] != "g:20:1" {
		t.Fatal(audit)
	}
	h.commit(wire.Command{Op: "revoke", ID: "g", Actor: "boss"}, wire.Command{Op: "advance", Day: 4}, child)
	h.run(second, "conflict")
	child.Amount = 1
	h.run(child, "disputed")
	h.payload = legacy
	h.run(wire.Command{Op: "terms", ID: "g"}, "upgrade")
	h.commit(wire.Command{Op: "upgrade"})
	h.check("terms", "g", "-:0:1:40")
	h.payload[len(h.payload)-2] ^= 1
	h.run(wire.Command{Op: "generation"}, "corrupt")
}

func held(t *testing.T) *history {
	h := &history{t: t, handle: Treasury}
	h.peer = func(s string, c wire.Command) wire.Result {
		if s != "charter" || c.Op != "unit" {
			t.Fatalf("unexpected call %s %+v", s, c)
		}
		return row(c.ID, "%s:boss:200:active", "co"+c.ID)
	}
	h.commit(wire.Command{Op: "pocket", ID: "p", Ref: "a", Kind: "swift"},
		wire.Command{Op: "pocket", ID: "q", Ref: "b", Kind: "swift"},
		wire.Command{Op: "deposit", ID: "w", Ref: "p", Amount: 200},
		wire.Command{Op: "corridor", ID: "f", Ref: "p", Key: "q", Amount: 150, Tax: 50},
		wire.Command{Op: "draft", ID: "w", Ref: "f", Actor: "maker", Amount: 100, Day: 1},
		wire.Command{Op: "amend", ID: "f", Amount: 100, Tax: 0},
		wire.Command{Op: "reserve", ID: "w", Actor: "approver", Key: "mandate"},
		wire.Command{Op: "suspend", ID: "p"}, wire.Command{Op: "advance", Day: 2})
	h.peer = nil
	h.check("position", "p", "a:coa:swift:suspended:200:101:0:0:99")
	h.check("wire", "w", "f:100:1:1:maker:mandate:approver:held")
	return h
}

func (h *history) expect(op, service string, want wire.Command, r wire.Result, code string) map[string]string {
	h.t.Helper()
	calls := 0
	h.peer = func(s string, c wire.Command) wire.Result {
		calls++
		if s != service || c != want {
			h.t.Fatalf("unexpected peer %s %+v, want %s %+v", s, c, service, want)
		}
		return r
	}
	rows := h.run(wire.Command{Op: op, ID: "w", Key: "receive", Actor: "receiver"}, code)
	if calls != 1 {
		h.t.Fatalf("%s called peer %d times", op, calls)
	}
	h.peer = nil
	return rows
}

func TestUncertainDeliveryAndResolution(t *testing.T) {
	h := held(t)
	approve := wire.Command{Op: "sign", Key: "treasury", ID: "w", Ref: "mandate", Site: "a", Actor: "approver", Kind: "release", Amount: 100}
	h.expect("approve", "charter", approve, reply("lost"), "deferred")
	h.expect("approve", "charter", approve, reply("ok"), "ok")
	h.commit(wire.Command{Op: "submit", ID: "w"})
	req := wire.Command{Op: "commit", ID: "w", Ref: "p", Key: "q", Kind: "swift", Amount: 100, Tax: 1}
	h.expect("transmit", "switchboard", req, reply("lost"), "deferred")
	rec := wire.Command{Op: "record", ID: "w"}
	h.expect("reconcile", "switchboard", rec, row("w", "p:q:swift:100:0:committed"), "mismatch")
	if got := h.expect("reconcile", "switchboard", rec, row("w", "p:q:swift:100:1:committed"), "ok"); got["w"] != "committed" {
		t.Fatal(got)
	}
	req.Op = "find"
	pending := bytes.Clone(h.payload)
	h.expect("locate", "switchboard", req, reply("rejected"), "ok")
	h.check("position", "p", "a:coa:swift:suspended:200:0:0:0:200")
	h.check("route", "f", "p:q:100:0:active:0:0")
	h.payload = pending
	h.expect("locate", "switchboard", req, reply("ok"), "ok")
	h.commit(wire.Command{Op: "settle", ID: "w"})
	h.check("position", "q", "b:cob:swift:open:100:0:0:100:0")
	posted := bytes.Clone(h.payload)
	h.commit(wire.Command{Op: "dispute", ID: "w", Actor: "reviewer"}, wire.Command{Op: "recall", ID: "w"})
	req.Op = "reverse"
	h.expect("compensate", "switchboard", req, reply("offline"), "deferred")
	h.expect("compensate", "switchboard", req, reply("ok"), "ok")
	h.check("position", "p", "a:coa:swift:suspended:199:0:0:0:199")
	h.check("route", "f", "p:q:100:0:active:0:1")
	h.payload = posted
	accept := wire.Command{Op: "sign", Key: "treasury", ID: "a/w", Ref: "receive", Site: "b", Actor: "receiver", Kind: "receive", Amount: 100}
	h.expect("accept", "charter", accept, reply("ok"), "ok")
	h.check("position", "q", "b:cob:swift:open:100:0:0:0:100")
}
