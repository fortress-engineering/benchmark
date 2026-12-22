package reporting

import (
	"testing"

	"network/wire"
)

func groupPack(t *testing.T) *history {
	h := &history{t: t, handler: Consolidation}
	h.commit(wire.Command{Op: "group", ID: "G", Actor: "boss", Kind: "EUR"})
	h.expect("recognition", wire.Command{Op: "owner", ID: "X"}, record("X", "U:A:control:locked"))
	h.commit(wire.Command{Op: "member", ID: "z", Ref: "G", Key: "X", Amount: 5000})
	h.expect("recognition", wire.Command{Op: "owner", ID: "Y"}, record("Y", "V:B:control:open"))
	h.commit(wire.Command{Op: "member", ID: "a", Ref: "G", Key: "Y", Amount: 10000},
		wire.Command{Op: "open", ID: "P", Ref: "G", Key: "June", Actor: "maker"},
		wire.Command{Op: "exclude", ID: "z"},
		wire.Command{Op: "stake", ID: "z", Amount: 10000},
		wire.Command{Op: "rate", ID: "P", Ref: "z", Amount: 5000})
	h.check(wire.Command{Op: "gather", ID: "P"}, "rate", nil)
	h.commit(wire.Command{Op: "rate", ID: "P", Ref: "a", Amount: 10000})
	h.check(wire.Command{Op: "perimeter", ID: "P"}, "ok", map[string]string{"z": "X:A:5000:5000", "a": "Y:B:10000:10000"})
	return h
}

func TestGatherRoundsTwiceAndEliminatesMatchedAmounts(t *testing.T) {
	h := groupPack(t)
	roll := wire.Command{Op: "roll", ID: "June"}
	gather := wire.Command{Op: "gather", ID: "P"}
	h.expect("recognition", roll, wire.Result{Code: "lost"})
	h.check(gather, "deferred", nil)
	h.expect("recognition", roll, record("e", "X:contract:line:-1000001"))
	h.check(gather, "invalid", nil)
	h.expect("recognition", roll, wire.Result{Code: "ok", Rows: map[string]string{
		"e": "X:trade:l:1", "f": "X:transfer:k:-5", "g": "ignored:other:h:100",
	}})
	h.commit(gather)
	h.check(wire.Command{Op: "imports", ID: "P"}, "ok", map[string]string{"e": "z:trade:l:1:1:1", "f": "z:transfer:k:-5:-3:-2"})
	h.expect("recognition", wire.Command{Op: "origin", ID: "trade"}, record("trade", "X:trade:I:writer:10:active"))
	h.commit(wire.Command{Op: "classify", ID: "P", Ref: "e"})
	h.expect("recognition", wire.Command{Op: "origin", ID: "transfer"}, record("transfer", "X:transfer:W:writer:20:active"))
	h.commit(wire.Command{Op: "classify", ID: "P", Ref: "f"})
	match := wire.Command{Op: "match", ID: "P", Ref: "f", Key: "a", Actor: "buyer", Amount: -2}
	h.check(match, "mismatch", nil)
	match.Amount = -3
	h.commit(match, wire.Command{Op: "contest", ID: "P", Ref: "f"})
	h.check(wire.Command{Op: "pair", ID: "P", Ref: "f"}, "ok", map[string]string{"f": "disputed:W:a:buyer"})
	h.check(wire.Command{Op: "submit", ID: "P"}, "incomplete", nil)
	h.commit(wire.Command{Op: "resolve", ID: "P", Ref: "f", Actor: "boss"}, wire.Command{Op: "submit", ID: "P"})
	report := map[string]string{"A": "-2:-1:-2:1", "B": "0:0:0:0"}
	h.check(wire.Command{Op: "report", ID: "P"}, "ok", report)

	sign := wire.Command{Op: "sign", ID: "P", Ref: "M", Actor: "boss", Site: "V", Key: "consolidation", Kind: "audit", Amount: 2}
	certify := wire.Command{Op: "certify", ID: "P", Ref: "M", Actor: "boss"}
	h.expect("charter", sign, wire.Result{Code: "lost"})
	h.check(certify, "deferred", nil)
	h.expect("charter", sign, wire.Result{Code: "ok"})
	h.commit(certify, wire.Command{Op: "release", ID: "P", Day: 20})
	h.check(wire.Command{Op: "pack", ID: "P", Version: 1}, "ok", map[string]string{"P": "G:June:maker:released"})

	h.commit(wire.Command{Op: "open", ID: "Q", Ref: "G", Key: "July", Actor: "maker"},
		wire.Command{Op: "rate", ID: "Q", Ref: "a", Amount: 10000})
	h.expect("recognition", wire.Command{Op: "roll", ID: "July"}, wire.Result{Code: "ok", Rows: map[string]string{}})
	h.commit(wire.Command{Op: "gather", ID: "Q"}, wire.Command{Op: "submit", ID: "Q"})
	sign.ID, sign.Amount = "Q", 1
	certify.ID = "Q"
	h.expect("charter", sign, wire.Result{Code: "ok"})
	h.commit(certify)
	h.check(wire.Command{Op: "release", ID: "Q", Day: 0}, "invalid", nil)
	h.check(wire.Command{Op: "release", ID: "Q", Day: 20}, "stale", nil)
	h.commit(wire.Command{Op: "release", ID: "Q", Day: 21})
	h.check(wire.Command{Op: "variance", ID: "Q", Ref: "P"}, "ok", map[string]string{"A": "-1", "B": "0"})
	h.check(wire.Command{Op: "archive", ID: "G"}, "ok", map[string]string{"1": "P:June:20", "2": "Q:July:21"})
	h.check(wire.Command{Op: "report", ID: "P"}, "ok", report)
}
