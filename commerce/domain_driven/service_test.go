package main

import (
	"bytes"
	"fmt"
	"network/wire"
	"testing"
)

type depotCmd = wire.Command
type depotTest struct {
	t                *testing.T
	data, stock      []byte
	remaining, calls int
	lose             bool
}

func (s *depotTest) peer(name string, c depotCmd) wire.Result {
	s.calls++
	var r wire.Result
	switch name {
	case "merchant":
		if c != (depotCmd{Op: "entitlement", ID: "S~O"}) {
			s.t.Fatal(c)
		}
		r = row(c.ID, "K:2:%d:100:0", s.remaining)
	case "warehouse":
		if c.ID != "R~P" {
			s.t.Fatal(c)
		}
		s.stock, r = warehouse(s.stock, c, nil)
	case "carrier":
		if c != (depotCmd{Op: "book", ID: "R~T", Ref: "D", Site: "S", Units: 1}) && c != (depotCmd{Op: "track", ID: "R~T"}) {
			s.t.Fatal(c)
		}
		r.Code = "ok"
	default:
		s.t.Fatal(name)
	}
	if s.lose {
		if r.Code != "ok" {
			s.t.Fatal(c, r)
		}
		return wire.Result{Code: "lost"}
	}
	return r
}

func (s *depotTest) run(c depotCmd, want string) {
	s.t.Helper()
	before := s.calls
	next, r := service(s.data, c, s.peer)
	if r.Code != want || r.Rows != nil || s.calls > before+1 || want != "ok" && !bytes.Equal(next, s.data) {
		s.t.Fatalf("%+v got %+v want %s", c, r, want)
	}
	s.data = next
}
func (s *depotTest) ok(c depotCmd) { s.t.Helper(); s.run(c, "ok") }
func (s *depotTest) check(op, id, want string, version int) {
	s.t.Helper()
	next, r := service(s.data, depotCmd{Op: op, ID: id, Version: version}, nil)
	if r.Code != "ok" || !bytes.Equal(next, s.data) || r.Rows[id] != want || len(r.Rows) != 1 {
		s.t.Fatalf("%s %s got %+v want %s", op, id, r, want)
	}
}
func (s *depotTest) retry(c depotCmd) {
	s.t.Helper()
	before := s.calls
	s.lose = true
	s.run(c, "deferred")
	s.lose = false
	s.ok(c)
	s.ok(c)
	if s.calls != before+2 {
		s.t.Fatal(c, s.calls-before)
	}
}
func newDepotTest(t *testing.T) *depotTest {
	s := &depotTest{t: t, remaining: 1}
	s.ok(depotCmd{Op: "policy", ID: "K", SKU: "K", Amount: 100, Tax: 10, Day: 1, Units: 1})
	s.ok(depotCmd{Op: "enroll", ID: "D", Ref: "S~O", Key: "K", Actor: "A"})
	return s
}

func TestServiceCoverageAndLimits(t *testing.T) {
	s := newDepotTest(t)
	s.run(depotCmd{Op: "advance", Day: 365001}, "invalid")
	s.ok(depotCmd{Op: "advance", Day: 2})
	ticket := depotCmd{Op: "ticket", ID: "T", Ref: "D", Site: "S", Actor: "A"}
	s.remaining = 0
	s.run(ticket, "review")
	s.remaining = 1
	s.ok(ticket)
	s.ok(depotCmd{Op: "diagnose", ID: "T", Actor: "B", Kind: "wear", Amount: 1000000})
	s.check("estimate", "T", "1000000:100:999900", 0)
	for i := 0; i < 20; i++ {
		s.ok(depotCmd{Op: "part", ID: fmt.Sprint(i), Ref: "T", SKU: "X", Units: 10000, Amount: 100000})
	}
	s.check("estimate", "T", "20001000000:100:20000999900", 0)
	s.ok(depotCmd{Op: "remove", ID: "0"})
	s.run(depotCmd{Op: "part", ID: "Extra", Ref: "T", SKU: "X", Units: 1, Amount: 1}, "limit")
	s.ok(depotCmd{Op: "cancel", ID: "T", Actor: "A"})
	s.ok(depotCmd{Op: "advance", Day: 3})
	ticket.ID = "Expired"
	s.ok(ticket)
	s.check("case", "Expired", "D:A:S:3:-:0:open", 1)
	s.ok(depotCmd{Op: "cancel", ID: "Expired", Actor: "A"})
	s.ok(depotCmd{Op: "retiredevice", ID: "D", Actor: "A"})
	s.run(depotCmd{Op: "enroll", ID: "D2", Ref: "S~O", Key: "K", Actor: "A"}, "shortage")
}

func TestServiceRecoveryAndClaims(t *testing.T) {
	s := newDepotTest(t)
	for _, c := range []depotCmd{{Op: "site", ID: "S", Units: 2}, {Op: "receive", ID: "I", Site: "S", SKU: "X", Units: 2}} {
		var r wire.Result
		s.stock, r = warehouse(s.stock, c, nil)
		if r.Code != "ok" {
			t.Fatal(c, r)
		}
	}
	s.ok(depotCmd{Op: "ticket", ID: "T", Ref: "D", Site: "S", Actor: "A"})
	s.ok(depotCmd{Op: "diagnose", ID: "T", Actor: "B", Kind: "failure", Amount: 50})
	s.ok(depotCmd{Op: "part", ID: "P", Ref: "T", SKU: "X", Units: 2, Amount: 10})
	s.ok(depotCmd{Op: "consent", ID: "T", Actor: "A", Amount: 10})
	s.ok(depotCmd{Op: "bench", ID: "V", Site: "S", Day: 1, Actor: "C", Units: 2})
	s.ok(depotCmd{Op: "schedule", ID: "T", Ref: "V"})
	s.retry(depotCmd{Op: "reserve", ID: "P"})
	s.run(depotCmd{Op: "reschedule", ID: "T", Ref: "Absent"}, "conflict")
	s.retry(depotCmd{Op: "install", ID: "P", Actor: "C"})
	s.ok(depotCmd{Op: "complete", ID: "T", Actor: "C"})
	s.run(depotCmd{Op: "release", ID: "T"}, "balance")
	s.ok(depotCmd{Op: "payment", ID: "R", Ref: "T", Amount: 10, Actor: "Cashier"})
	s.retry(depotCmd{Op: "release", ID: "T"})
	s.retry(depotCmd{Op: "close", ID: "T"})
	s.ok(depotCmd{Op: "file", ID: "F", Ref: "T", Actor: "D"})
	s.ok(depotCmd{Op: "assess", ID: "F", Actor: "E", Amount: 20})
	s.ok(depotCmd{Op: "snapshot", ID: "Old", Site: "S"})
	s.check("invoice", "T", "70:60:10:0:0:0", 0)
	s.ok(depotCmd{Op: "appeal", ID: "F", Actor: "D"})
	s.run(depotCmd{Op: "decide", ID: "F", Actor: "E", Amount: 40}, "forbidden")
	s.ok(depotCmd{Op: "decide", ID: "F", Actor: "Judge", Amount: 40})
	s.ok(depotCmd{Op: "snapshot", ID: "New", Site: "S"})
	s.check("report", "Old", "1:1:70:60:10:0:60:0:0", 0)
	s.check("report", "New", "1:1:70:60:10:0:0:40:20", 0)
	s.check("report", "New", "1:1:70:60:10:0", 1)
	s.check("invoice", "T", "70:60:10:0:40:20", 0)
	s.ok(depotCmd{Op: "recall", ID: "R", SKU: "K", Site: "S", Day: 1})
	s.ok(depotCmd{Op: "ticket", ID: "A", Ref: "D", Site: "S", Key: "R", Actor: "A"})
	s.ok(depotCmd{Op: "lift", ID: "R"})
	s.ok(depotCmd{Op: "diagnose", ID: "A", Actor: "B", Kind: "damage", Amount: 200})
	s.ok(depotCmd{Op: "consent", ID: "A", Actor: "A"})
	s.ok(depotCmd{Op: "schedule", ID: "A", Ref: "V"})
	s.ok(depotCmd{Op: "complete", ID: "A", Actor: "C"})
	s.check("device", "D", "S~O:K:A:1:2:active:1:40:A", 0)
	s.check("bulletin", "R", "K:S:1:lifted:1", 0)
	s.check("estimate", "T", "70:60:10", 0)
}
