package reporting_test

import (
	"testing"

	"network/group/reporting"
	"network/wire"
)

func collecting(t *testing.T) *service {
	t.Helper()
	s := &service{t: t, handler: reporting.Consolidation}
	s.ok(wire.Command{Op: "group", ID: "G", Actor: "officer", Kind: "USD"})
	for _, member := range []string{"Z", "A"} {
		book := "B" + member
		s.peer(wire.Command{Op: "member", ID: member, Ref: "G", Key: book, Amount: 5000}, "recognition",
			wire.Command{Op: "owner", ID: book}, wire.Result{Code: "ok", Rows: map[string]string{book: "U" + member + ":C" + member + ":boss:open"}}, "ok")
	}
	s.ok(wire.Command{Op: "open", ID: "P", Ref: "G", Key: "Q", Actor: "maker"},
		wire.Command{Op: "exclude", ID: "A"}, wire.Command{Op: "stake", ID: "Z", Amount: 10000})
	s.command(wire.Command{Op: "gather", ID: "P"}, "rate")
	s.ok(wire.Command{Op: "rate", ID: "P", Ref: "Z", Amount: 5000}, wire.Command{Op: "rate", ID: "P", Ref: "A", Amount: 10000})
	return s
}

func TestSignedRoundingAndElimination(t *testing.T) {
	s := collecting(t)
	gather := wire.Command{Op: "gather", ID: "P"}
	roll := wire.Command{Op: "roll", ID: "Q"}
	s.peer(gather, "recognition", roll, wire.Result{Code: "lost"}, "deferred")
	s.peer(gather, "recognition", roll, wire.Result{Code: "ok", Rows: map[string]string{"E": "BZ:C:L:-1000001"}}, "invalid")
	s.peer(gather, "recognition", roll, wire.Result{Code: "ok", Rows: map[string]string{
		"E": "BZ:C:L:-1", "F": "BZ:D:M:5", "other": "BX:T:R:1"}}, "ok")
	s.read(wire.Command{Op: "imports", ID: "P"}, map[string]string{"E": "Z:C:L:-1:-1:-1", "F": "Z:D:M:5:3:2"})
	s.peer(wire.Command{Op: "classify", ID: "P", Ref: "E"}, "recognition", wire.Command{Op: "origin", ID: "C"},
		wire.Result{Code: "ok", Rows: map[string]string{"C": "BZ:transfer:W:author:7:active"}}, "ok")
	s.peer(wire.Command{Op: "classify", ID: "P", Ref: "F"}, "recognition", wire.Command{Op: "origin", ID: "D"},
		wire.Result{Code: "ok", Rows: map[string]string{"D": "BZ:term:I:author:5:active"}}, "ok")
	match := wire.Command{Op: "match", ID: "P", Ref: "E", Key: "A", Actor: "purchaser", Amount: 1}
	s.command(match, "mismatch")
	match.Amount = -1
	s.ok(match, wire.Command{Op: "contest", ID: "P", Ref: "E"})
	s.read(wire.Command{Op: "pair", ID: "P", Ref: "E"}, map[string]string{"E": "disputed:W:A:purchaser"})
	s.command(wire.Command{Op: "submit", ID: "P"}, "incomplete")
	s.ok(wire.Command{Op: "resolve", ID: "P", Ref: "E", Actor: "officer"}, wire.Command{Op: "submit", ID: "P"})
	s.read(wire.Command{Op: "report", ID: "P"}, map[string]string{"CA": "0:0:0:0", "CZ": "2:1:-1:2"})
	certify := wire.Command{Op: "certify", ID: "P", Ref: "M", Actor: "officer"}
	sign := wire.Command{Op: "sign", ID: "P", Ref: "M", Site: "UA", Actor: "officer", Key: "consolidation", Kind: "audit", Amount: 2}
	s.peer(certify, "charter", sign, wire.Result{Code: "lost"}, "deferred")
	s.peer(certify, "charter", sign, wire.Result{Code: "ok"}, "ok")
	s.ok(wire.Command{Op: "release", ID: "P", Day: 7})
	s.read(wire.Command{Op: "pack", ID: "P", Version: 1}, map[string]string{"P": "G:Q:maker:released"})
	s.ok(wire.Command{Op: "open", ID: "P2", Ref: "G", Key: "Q2", Actor: "maker"}, wire.Command{Op: "rate", ID: "P2", Ref: "Z", Amount: 50000})
	s.peer(wire.Command{Op: "gather", ID: "P2"}, "recognition", wire.Command{Op: "roll", ID: "Q2"},
		wire.Result{Code: "ok", Rows: map[string]string{}}, "ok")
	s.ok(wire.Command{Op: "submit", ID: "P2"})
	certify.ID = "P2"
	sign.ID, sign.Site, sign.Amount = "P2", "UZ", 1
	s.peer(certify, "charter", sign, wire.Result{Code: "ok"}, "ok")
	s.command(wire.Command{Op: "release", ID: "P2", Day: 0}, "invalid")
	s.command(wire.Command{Op: "release", ID: "P2", Day: 7}, "stale")
	s.ok(wire.Command{Op: "release", ID: "P2", Day: 8})
	s.read(wire.Command{Op: "variance", ID: "P2", Ref: "P"}, map[string]string{"CA": "0", "CZ": "-2"})
	s.read(wire.Command{Op: "archive", ID: "G"}, map[string]string{"1": "P:Q:7", "2": "P2:Q2:8"})
}
