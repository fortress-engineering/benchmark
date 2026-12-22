package reporting

import (
	"testing"

	"network/wire"
)

func TestFrozenPerimeterAndRelease(t *testing.T) {
	h := &history{t: t, handler: Consolidation}
	h.ok(wire.Command{Op: "group", ID: "g", Actor: "officer", Kind: "USD"})
	for _, id := range []string{"z", "a"} {
		h.peer(wire.Command{Op: "member", ID: id, Ref: "g", Key: id, Amount: 5000}, "ok", "recognition", wire.Command{Op: "owner", ID: id}, wire.Result{Code: "ok", Rows: map[string]string{id: "unit" + id + ":" + id + ":controller:locked"}})
	}
	h.ok(wire.Command{Op: "open", ID: "p", Ref: "g", Actor: "prep", Key: "cut"})
	h.ok(wire.Command{Op: "exclude", ID: "z"})
	h.ok(wire.Command{Op: "stake", ID: "a", Amount: 10000})
	gather := wire.Command{Op: "gather", ID: "p"}
	roll := wire.Command{Op: "roll", ID: "cut"}
	h.check(gather, "rate", nil, nil)
	for _, member := range []string{"z", "a"} {
		h.ok(wire.Command{Op: "rate", ID: "p", Ref: member, Amount: 5000})
	}
	h.peer(gather, "upgrade", "recognition", roll, wire.Result{Code: "upgrade"})
	h.peer(gather, "deferred", "recognition", roll, wire.Result{Code: "lost"})
	h.peer(gather, "invalid", "recognition", roll, wire.Result{Code: "ok", Rows: map[string]string{"bad": "z:A:L:-1000001"}})
	h.peer(gather, "ok", "recognition", roll, wire.Result{Code: "ok", Rows: map[string]string{"plus": "z:A:L:1", "minus": "z:B:M:-5", "other": "other:D:N:4"}})
	h.check(wire.Command{Op: "imports", ID: "p"}, "ok", map[string]string{"plus": "z:A:L:1:1:1", "minus": "z:B:M:-5:-3:-2"}, nil)
	h.check(wire.Command{Op: "pair", ID: "p", Ref: "minus"}, "ok", map[string]string{"minus": "pending:-:-:-"}, nil)
	h.peer(wire.Command{Op: "classify", ID: "p", Ref: "plus"}, "ok", "recognition", wire.Command{Op: "origin", ID: "A"}, wire.Result{Code: "ok", Rows: map[string]string{"A": "z:trade:key:maker:10:active"}})
	h.peer(wire.Command{Op: "classify", ID: "p", Ref: "minus"}, "ok", "recognition", wire.Command{Op: "origin", ID: "B"}, wire.Result{Code: "ok", Rows: map[string]string{"B": "z:transfer:wire:maker:10:active"}})
	h.check(wire.Command{Op: "match", ID: "p", Ref: "minus", Key: "z", Actor: "prep"}, "domestic", nil, nil)
	h.ok(wire.Command{Op: "match", ID: "p", Ref: "minus", Key: "a", Actor: "buyer", Amount: -3})
	h.ok(wire.Command{Op: "contest", ID: "p", Ref: "minus"})
	h.check(wire.Command{Op: "pair", ID: "p", Ref: "minus"}, "ok", map[string]string{"minus": "disputed:wire:a:buyer"}, nil)
	h.check(wire.Command{Op: "submit", ID: "p"}, "incomplete", nil, nil)
	h.ok(wire.Command{Op: "resolve", ID: "p", Ref: "minus", Actor: "officer"})
	h.ok(wire.Command{Op: "submit", ID: "p"})
	totals := map[string]string{"a": "0:0:0:0", "z": "-2:-1:-2:1"}
	h.check(wire.Command{Op: "report", ID: "p"}, "ok", totals, nil)
	certify := wire.Command{Op: "certify", ID: "p", Ref: "right", Actor: "officer"}
	sign := wire.Command{Op: "sign", ID: "p", Ref: "right", Site: "unita", Actor: "officer", Key: "consolidation", Kind: "audit", Amount: 2}
	h.peer(certify, "deferred", "charter", sign, wire.Result{Code: "lost"})
	h.peer(certify, "ok", "charter", sign, wire.Result{Code: "ok"})
	h.ok(wire.Command{Op: "release", ID: "p", Day: 10})
	h.read("pack", "p", "g:cut:prep:released:10:1")
	h.ok(wire.Command{Op: "open", ID: "q", Ref: "g", Actor: "prep", Key: "empty"})
	h.ok(wire.Command{Op: "rate", ID: "q", Ref: "a", Amount: 1})
	h.peer(wire.Command{Op: "gather", ID: "q"}, "ok", "recognition", wire.Command{Op: "roll", ID: "empty"}, wire.Result{Code: "ok", Rows: map[string]string{}})
	h.ok(wire.Command{Op: "submit", ID: "q"})
	certify.ID, sign.ID, sign.Amount = "q", "q", 1
	h.peer(certify, "ok", "charter", sign, wire.Result{Code: "ok"})
	h.check(wire.Command{Op: "release", ID: "q", Day: 0}, "invalid", nil, nil)
	h.check(wire.Command{Op: "release", ID: "q", Day: 10}, "stale", nil, nil)
	h.ok(wire.Command{Op: "release", ID: "q", Day: 11})
	h.check(wire.Command{Op: "variance", ID: "q", Ref: "p"}, "ok", map[string]string{"a": "0", "z": "-1"}, nil)
	h.check(wire.Command{Op: "archive", ID: "g"}, "ok", map[string]string{"1": "p:cut:10", "2": "q:empty:11"}, nil)
	h.check(wire.Command{Op: "report", ID: "p"}, "ok", totals, nil)
}
