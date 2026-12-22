package continuity_test

import (
	"network/group/continuity"
	"network/wire"
	"testing"
)

func coverTest(t *testing.T) *authority {
	a := &authority{t: t, handle: continuity.Cover}
	a.peer = func(service string, c command) wire.Result {
		var value string
		switch service + "/" + c.Op {
		case "charter/unit":
			value = "company:supervisor:1000:active"
		case "charter/sign":
			return wire.Result{Code: "ok"}
		case "outage/finding":
			value = "asset:unit:1:24:0:10:200"
		case "treasury/wire":
			value = "bank:" + c.ID + ":1:1:maker:mandate:approver:final"
		default:
			t.Fatalf("unexpected service %s %+v", service, c)
		}
		if c != (command{Op: c.Op, ID: c.ID}) {
			t.Fatalf("unexpected projection fields %+v", c)
		}
		return wire.Result{Code: "ok", Rows: rows{c.ID: value}}
	}
	a.ok(command{Op: "quote", ID: "P", Site: "unit", Amount: 100, Tax: 5000, Units: 10, Actor: "underwriter"})
	return a
}

func bind() command {
	return command{Op: "bind", ID: "P", Actor: "director", Ref: "mandate", Day: 1}
}

func notice(id string) command {
	return command{Op: "notify", ID: id, Key: "event" + id, Actor: "client", Ref: "P"}
}

func TestLostSignatureReplies(t *testing.T) {
	a := coverTest(t)
	normal := a.peer
	committed := map[string]command{}
	a.peer = func(service string, c command) wire.Result {
		if c.Op != "sign" {
			return normal(service, c)
		}
		expected := command{Op: "sign", ID: "P", Ref: "mandate", Actor: "director", Site: "unit", Key: "cover", Kind: "procure", Amount: 100}
		if c.ID == "p/C" {
			expected.ID, expected.Actor, expected.Ref, expected.Kind, expected.Amount = "p/C", "officer", "fund", "receive", 51
		}
		if service != "charter" || c != expected {
			t.Fatalf("unexpected signature %s %+v", service, c)
		}
		if original, ok := committed[c.ID]; ok {
			if c != original {
				t.Fatal("signature changed after an uncertain commit")
			}
			return wire.Result{Code: "ok"}
		}
		committed[c.ID] = c
		return wire.Result{Code: "lost"}
	}
	a.check(bind(), "deferred", nil)
	a.read("policy", "P", "unit:underwriter:100:5000:10:quoted:0:0")
	a.ok(bind(), notice("C"), command{Op: "adjust", ID: "C", Actor: "adjuster", Amount: 101},
		command{Op: "respond", ID: "C", Actor: "client", Kind: "agree"})
	auth := command{Op: "authorize", ID: "C", Actor: "officer", Ref: "fund"}
	a.check(auth, "deferred", nil)
	a.read("claim", "C", "P:eventC:client:agreed:adjuster:51:0:1")
	a.ok(auth)
	a.read("claim", "C", "P:eventC:client:authorized:adjuster:51:0:1")
	if len(committed) != 2 {
		t.Fatal("wrong number of signatures")
	}
}

func TestArbitrationAndAggregateLimit(t *testing.T) {
	a := coverTest(t)
	a.ok(bind(), notice("A"), notice("B"), notice("C"),
		command{Op: "adjust", ID: "A", Actor: "j", Amount: 151},
		command{Op: "respond", ID: "A", Actor: "client", Kind: "object"},
		command{Op: "adjust", ID: "B", Actor: "j", Amount: 130})
	a.read("exposure", "P", "100:0:0")
	a.check(command{Op: "history", ID: "B"}, "ok", rows{"1": "j:130:65:24"})
	a.check(command{Op: "arbitrate", ID: "A", Actor: "j", Kind: "revise"}, "separation", nil)
	a.ok(command{Op: "arbitrate", ID: "A", Actor: "arbiter", Kind: "revise"})
	a.read("claim", "A", "P:eventA:client:reopened:j:0:0:1")
	a.read("exposure", "P", "24:0:76")
	a.ok(command{Op: "adjust", ID: "A", Actor: "k", Amount: 200},
		command{Op: "respond", ID: "A", Actor: "client", Kind: "object"},
		command{Op: "arbitrate", ID: "A", Actor: "j", Kind: "uphold"},
		command{Op: "authorize", ID: "A", Actor: "officer", Ref: "fund"},
		command{Op: "apply", ID: "A", Ref: "10"})
	a.check(command{Op: "history", ID: "A"}, "ok", rows{"1": "j:151:76:76", "2": "k:200:100:76"})
	a.read("claim", "A", "P:eventA:client:partial:k:66:10:2")
	a.check(command{Op: "apply", ID: "A", Ref: "10"}, "duplicate", nil)
	a.check(command{Op: "apply", ID: "A", Ref: "67"}, "excess", nil)
	a.read("exposure", "P", "90:10:0")
	a.ok(command{Op: "apply", ID: "A", Ref: "66"}, command{Op: "adjust", ID: "C", Actor: "j", Amount: 125},
		command{Op: "respond", ID: "C", Actor: "client", Kind: "agree"})
	a.check(command{Op: "payments", ID: "A"}, "ok", rows{"10": "10", "66": "66"})
	a.check(command{Op: "authorize", ID: "C", Actor: "officer", Ref: "fund"}, "empty", nil)
	a.ok(command{Op: "clear", ID: "C"}, command{Op: "advance", Day: 31}, command{Op: "lapse", ID: "P"}, notice("D"))
	a.check(command{Op: "close", ID: "P"}, "early", nil)
	a.ok(command{Op: "advance", Day: 32})
	a.check(notice("E"), "late", nil)
	a.check(command{Op: "close", ID: "P"}, "pending", nil)
	a.ok(command{Op: "respond", ID: "B", Actor: "client", Kind: "object"},
		command{Op: "arbitrate", ID: "B", Actor: "arbiter", Kind: "deny"},
		command{Op: "withdraw", ID: "D", Actor: "client"}, command{Op: "close", ID: "P"})
	a.read("statement", "P", "4:1:76:24:840")
	a.read("exposure", "P", "0:76:24")
}

func TestFindingBoundaryAndPeerFailure(t *testing.T) {
	a := coverTest(t)
	a.ok(bind())
	for _, test := range []struct{ code, projection, want string }{
		{"offline", "", "deferred"},
		{"conflict", "", "conflict"},
		{"ok", "asset:unit:25:25:0:0:0", "uncovered"},
		{"ok", "asset:other:1:25:0:0:0", "mismatch"},
		{"ok", "asset:unit:24:25:0:0:0", "early"},
		{"ok", "asset:unit:24:24:0:0:0", "ok"},
	} {
		a.peer = func(service string, c command) wire.Result {
			return wire.Result{Code: test.code, Rows: rows{c.ID: test.projection}}
		}
		a.check(notice("A"), test.want, nil)
	}
	a.peer = nil
	a.read("loss", "A", "asset:24:24:0:0")
	a.check(command{Op: "notify", ID: "B", Ref: "P", Key: "eventA", Actor: "underwriter"}, "duplicate", nil)
}
