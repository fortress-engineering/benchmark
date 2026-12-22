package border_test

import (
	"bytes"
	"network/group/border"
	"network/wire"
	"testing"
)

func planned(t *testing.T) *history {
	t.Helper()
	customs := delivered(t)
	h := &history{t: t, handle: border.Transit}
	read := func(to string, c command) wire.Result {
		if to != "customs" {
			t.Fatalf("wrong peer %s", to)
		}
		next, r := customs.handle(customs.state, c, nil)
		if !bytes.Equal(next, customs.state) {
			t.Fatal("peer projection changed customs")
		}
		return r
	}
	register := command{Op: "register", ID: "bad", Ref: "L", Site: "other", SKU: "K", Units: 6}
	h.expect(register, read, "ok", nil)
	h.expect(command{Op: "validate", ID: "bad"}, read, "ok", nil)
	h.expect(command{Op: "admit", ID: "bad"}, read, "mismatch", nil)
	h.reject(command{Op: "register", ID: "B", Ref: "L", Site: "Z", SKU: "K", Units: 0}, "duplicate")
	h.run(command{Op: "void", ID: "bad"})
	register.ID, register.Site = "B", "Z"
	h.expect(register, read, "ok", nil)
	h.expect(command{Op: "validate", ID: "B"}, read, "ok", nil)
	h.expect(command{Op: "admit", ID: "B"}, read, "ok", nil)
	h.read(command{Op: "batch", ID: "B"}, "L:I:K:Z:6:available:D:A:IN:0:0")
	h.run(command{Op: "license", ID: "R", Kind: "US", SKU: "K", Units: 5, Day: 2},
		command{Op: "carrier", ID: "C", Actor: "dispatcher", Amount: 6},
		command{Op: "book", ID: "S", Ref: "B", Key: "R", Units: 4, Actor: "sender"})
	h.reject(command{Op: "book", ID: "X", Ref: "B", Key: "R", Units: 3, Actor: "sender"}, "shortage")
	h.reject(command{Op: "book", ID: "X", Ref: "B", Key: "R", Units: 2, Actor: "sender"}, "quota")
	return h
}

func loaded(t *testing.T) *history {
	t.Helper()
	h := planned(t)
	h.run(command{Op: "assign", ID: "S", Ref: "C", Day: 1},
		command{Op: "book", ID: "X", Ref: "B", Key: "R", Units: 1, Actor: "sender"})
	h.reject(command{Op: "assign", ID: "X", Ref: "C", Day: 1}, "busy")
	h.run(command{Op: "cancel", ID: "X"})
	approve := command{Op: "approve", ID: "S", Ref: "M", Site: "U", Actor: "auditor"}
	sign := command{Op: "sign", ID: "S", Ref: "M", Site: "U", Actor: "auditor", Key: "transit", Kind: "ship", Amount: 4}
	h.peer(approve, "charter", sign, "lost", "", "deferred")
	h.run(command{Op: "unassign", ID: "S"}, command{Op: "assign", ID: "S", Ref: "C", Day: 2})
	h.reject(approve, "stale")
	h.run(command{Op: "advance", Day: 2}, command{Op: "ground", ID: "C"})
	h.peer(approve, "charter", sign, "ok", "", "ok")
	h.run(command{Op: "advance", Day: 4}, command{Op: "revoke", ID: "R"})
	reserve := command{Op: "reserve", ID: "S"}
	intent := command{Op: "reserve", ID: "T~S", Site: "Z", SKU: "K", Units: 4}
	h.peer(reserve, "warehouse", intent, "shortage", "", "shortage")
	h.peer(reserve, "warehouse", intent, "lost", "", "deferred")
	h.peer(reserve, "warehouse", intent, "duplicate", "", "ok")
	return h
}

func TestDispatchAndLoss(t *testing.T) {
	h := loaded(t)
	h.run(command{Op: "depart", ID: "S"})
	dispatch := command{Op: "dispatch", ID: "S"}
	intent := command{Op: "dispatch", ID: "T~S"}
	h.peer(dispatch, "warehouse", intent, "lost", "", "deferred")
	h.read(command{Op: "authority", ID: "R"}, "US:K:2:5:revoked:4:0")
	h.peer(dispatch, "warehouse", intent, "conflict", "", "ok")
	h.read(command{Op: "batch", ID: "B"}, "L:I:K:Z:6:available:D:A:IN:0:4")
	h.read(command{Op: "loss", ID: "S"}, "-:0:0:0:0")
	h.reject(command{Op: "receive", ID: "S", Actor: "dispatcher", Units: 5}, "separation")
	h.run(command{Op: "receive", ID: "S", Actor: "receiver", Units: 1},
		command{Op: "survey", ID: "S", Actor: "sender", Amount: 20},
		command{Op: "recover", ID: "S", Units: 1})
	h.reject(command{Op: "settle", ID: "S", Amount: 41}, "invalid")
	h.run(command{Op: "settle", ID: "S", Amount: 30})
	h.read(command{Op: "loss", ID: "S"}, "receiver:2:20:40:30")
	h.read(command{Op: "shipment", ID: "S", Version: 1}, "B:R:4:sender:C:2:settled")
	h.read(command{Op: "shipment", ID: "S"}, "B:R:4:sender:C:2:settled:4:2")
	h.expect(command{Op: "arrivals", ID: "C"}, nil, "ok", map[string]string{"S": "4:2:2:2"})
}

func TestRecallReleasesBothHolds(t *testing.T) {
	h := loaded(t)
	h.run(command{Op: "recall", ID: "S"})
	h.reject(command{Op: "depart", ID: "S"}, "conflict")
	release := command{Op: "release", ID: "S"}
	cancel := command{Op: "cancel", ID: "T~S"}
	h.peer(release, "warehouse", cancel, "lost", "", "deferred")
	h.read(command{Op: "batch", ID: "B"}, "L:I:K:Z:6:available:D:A:IN:4:0")
	h.peer(release, "warehouse", cancel, "conflict", "", "ok")
	h.read(command{Op: "authority", ID: "R"}, "US:K:2:5:revoked:0:0")
	h.read(command{Op: "batch", ID: "B"}, "L:I:K:Z:6:available:D:A:IN:0:0")
}
