package reporting

import (
	"testing"

	"network/wire"
)

func TestGatherSignedRoundingAndRelease(t *testing.T) {
	h := history{t: t, handler: Consolidation}
	h.apply(wire.Command{Op: "group", ID: "G", Actor: "Officer", Kind: "USD"})
	h.step(wire.Command{Op: "member", ID: "z", Ref: "G", Key: "B", Amount: 5000}, "ok", nil,
		observe("recognition", "owner", "B", "U:Company:M:open"))
	h.step(wire.Command{Op: "member", ID: "A", Ref: "G", Key: "C", Amount: 10000}, "ok", nil,
		observe("recognition", "owner", "C", "V:Other:N:locked"))
	h.apply(wire.Command{Op: "open", ID: "P", Ref: "G", Key: "D", Actor: "Preparer"},
		wire.Command{Op: "exclude", ID: "A"}, wire.Command{Op: "stake", ID: "z", Amount: 1},
		wire.Command{Op: "rate", ID: "P", Ref: "z", Amount: 5000})
	gather := wire.Command{Op: "gather", ID: "P"}
	h.step(gather, "rate", nil, nil)
	h.apply(wire.Command{Op: "rate", ID: "P", Ref: "A", Amount: 10000})
	feed := &exchange{"recognition", wire.Command{Op: "roll", ID: "D"}, wire.Result{Code: "offline"}}
	h.step(gather, "deferred", nil, feed)
	feed.reply = wire.Result{Code: "upgrade"}
	h.step(gather, "upgrade", nil, feed)
	feed.reply = wire.Result{Code: "ok", Rows: map[string]string{"one": "B:T:L:-1", "two": "B:S:K:5", "out": "X:S:Y:9", "bad": "C:S:K:-1000001"}}
	h.step(gather, "invalid", nil, feed)
	delete(feed.reply.Rows, "bad")
	h.step(gather, "ok", nil, feed)
	h.step(wire.Command{Op: "imports", ID: "P"}, "ok", rows{"one": "z:T:L:-1:-1:-1", "two": "z:S:K:5:3:2"}, nil)
	pair := wire.Command{Op: "pair", ID: "P", Ref: "one"}
	h.step(pair, "ok", rows{"one": "pending:-:-:-"}, nil)
	h.step(wire.Command{Op: "classify", ID: "P", Ref: "one"}, "ok", nil,
		observe("recognition", "origin", "T", "B:transfer:Wire:M:7:active"))
	h.step(wire.Command{Op: "classify", ID: "P", Ref: "two"}, "ok", nil,
		observe("recognition", "origin", "S", "B:trade:Sale:M:9:active"))
	h.apply(wire.Command{Op: "match", ID: "P", Ref: "one", Key: "A", Actor: "Witness", Amount: -1},
		wire.Command{Op: "contest", ID: "P", Ref: "one"})
	h.step(pair, "ok", rows{"one": "disputed:Wire:A:Witness"}, nil)
	h.step(wire.Command{Op: "submit", ID: "P"}, "incomplete", nil, nil)
	h.apply(wire.Command{Op: "resolve", ID: "P", Ref: "one", Actor: "Officer"}, wire.Command{Op: "submit", ID: "P"})
	report := wire.Command{Op: "report", ID: "P"}
	totals := rows{"Company": "2:1:-1:2", "Other": "0:0:0:0"}
	h.step(report, "ok", totals, nil)
	certify := wire.Command{Op: "certify", ID: "P", Ref: "M", Actor: "Officer"}
	sign := &exchange{"charter", wire.Command{Op: "sign", ID: "P", Ref: "M", Key: "consolidation", Site: "V", Actor: "Officer", Kind: "audit", Amount: 2}, wire.Result{Code: "lost"}}
	h.step(certify, "deferred", nil, sign)
	sign.reply.Code = "ok"
	h.step(certify, "ok", nil, sign)
	h.apply(wire.Command{Op: "release", ID: "P", Day: 5})
	h.step(wire.Command{Op: "pack", ID: "P", Version: 1}, "ok", rows{"P": "G:D:Preparer:released"}, nil)
	h.apply(wire.Command{Op: "open", ID: "Q", Ref: "G", Key: "E", Actor: "Preparer"},
		wire.Command{Op: "rate", ID: "Q", Ref: "z", Amount: 5000})
	feed.request.ID = "E"
	feed.reply.Rows = map[string]string{}
	h.step(wire.Command{Op: "gather", ID: "Q"}, "ok", nil, feed)
	h.apply(wire.Command{Op: "submit", ID: "Q"})
	certify.ID = "Q"
	sign.request.ID = "Q"
	sign.request.Site = "U"
	sign.request.Amount = 1
	h.step(certify, "ok", nil, sign)
	h.step(wire.Command{Op: "release", ID: "Q", Day: 0}, "invalid", nil, nil)
	h.step(wire.Command{Op: "release", ID: "Q", Day: 5}, "stale", nil, nil)
	h.apply(wire.Command{Op: "release", ID: "Q", Day: 6})
	h.step(wire.Command{Op: "variance", ID: "Q", Ref: "P"}, "ok", rows{"Company": "-2", "Other": "0"}, nil)
	h.step(wire.Command{Op: "archive", ID: "G"}, "ok", rows{"1": "P:D:5", "2": "Q:E:6"}, nil)
	h.step(report, "ok", totals, nil)
}
