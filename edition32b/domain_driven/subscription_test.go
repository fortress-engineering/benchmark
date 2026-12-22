package main

import (
	"bytes"
	"network/wire"
	"strconv"
	"testing"
)

type subCmd = wire.Command

type subscriptionTest struct {
	t               *testing.T
	state, merchant []byte
	calls, exports  int
	lose            bool
}

func (s *subscriptionTest) peer(name string, c subCmd) wire.Result {
	s.calls++
	switch {
	case name == "service" && c == (subCmd{Op: "device", ID: "D", Version: 2}):
		return row("D", "S~O:P:A:1:10:active:0:100:-")
	case name == "merchant" && c == (subCmd{Op: "entitlement", ID: "S~O", Version: 2}):
		return row("S~O", "K:1:1:100:0")
	case name == "merchant" && c.Op == "fund" && c.ID == "U~I":
		s.exports++
		var r wire.Result
		s.merchant, r = merchant(s.merchant, c, nil)
		if s.lose {
			return wire.Result{Code: "lost"}
		}
		return r
	}
	s.t.Fatal(name, c)
	return wire.Result{}
}

func (s *subscriptionTest) run(c subCmd, want string) {
	s.t.Helper()
	before := s.calls
	next, r := subscription(s.state, c, s.peer)
	if r.Code != want || r.Rows != nil || s.calls > before+1 || want != "ok" && !bytes.Equal(next, s.state) {
		s.t.Fatal(c, r, want)
	}
	s.state = next
}
func (s *subscriptionTest) ok(c subCmd) { s.t.Helper(); s.run(c, "ok") }
func (s *subscriptionTest) check(c subCmd, want string) {
	s.t.Helper()
	next, r := subscription(s.state, c, nil)
	key := c.ID
	if c.Op == "wallet" {
		key = c.Actor
	}
	if r.Code != "ok" || len(r.Rows) != 1 || r.Rows[key] != want || !bytes.Equal(next, s.state) {
		s.t.Fatal(c, r, want)
	}
}

func (s *subscriptionTest) activate() {
	s.t.Helper()
	s.ok(subCmd{Op: "seal", ID: "P"})
	s.ok(subCmd{Op: "apply", ID: "C", Ref: "D", Key: "P", Actor: "A"})
	s.ok(subCmd{Op: "activate", ID: "C"})
}

func TestSubscriptionCumulativeRecognition(t *testing.T) {
	s := subscriptionTest{t: t}
	s.ok(subCmd{Op: "plan", ID: "P", SKU: "K", Day: 3, Amount: 101, Units: 2, Tax: 1000})
	s.run(subCmd{Op: "seal", ID: "P"}, "empty")
	s.ok(subCmd{Op: "band", ID: "B", Ref: "P", Units: 3, Amount: 4})
	s.run(subCmd{Op: "band", ID: "E", Ref: "P", Units: 3, Amount: 9}, "invalid")
	s.ok(subCmd{Op: "band", ID: "E", Ref: "P", Units: 8, Amount: 9})
	s.activate()
	s.check(subCmd{Op: "price", ID: "P", Units: 2}, "101:2:0:0:10:111")
	s.check(subCmd{Op: "price", ID: "P", Units: 5}, "101:2:3:12:11:124")
	s.run(subCmd{Op: "price", ID: "P", Units: 11}, "ceiling")
	event := subCmd{Op: "event", ID: "X", Ref: "C", Day: 1, Units: 6}
	s.ok(event)
	s.ok(subCmd{Op: "advance", Day: 2})
	s.ok(subCmd{Op: "event", ID: "Y", Ref: "C", Day: 2, Units: 3})
	s.run(subCmd{Op: "adjust", ID: "J", Ref: "X", Units: 2, Actor: "B"}, "ceiling")
	s.ok(subCmd{Op: "adjust", ID: "J", Ref: "X", Units: -1, Actor: "B"})
	s.check(subCmd{Op: "estimate", ID: "C"}, "101:2:6:39:14:154")
	s.ok(subCmd{Op: "plan", ID: "Q", SKU: "K", Day: 2, Amount: 1})
	s.ok(subCmd{Op: "band", ID: "Other", Ref: "Q", Units: 1, Amount: 1})
	s.ok(subCmd{Op: "seal", ID: "Q"})
	s.ok(subCmd{Op: "change", ID: "C", Ref: "Q", Actor: "A"})
	s.ok(subCmd{Op: "withdraw", ID: "Q"})
	s.ok(subCmd{Op: "advance", Day: 5})
	s.ok(subCmd{Op: "bill", ID: "I", Ref: "C"})
	s.ok(event)
	s.check(subCmd{Op: "reading", ID: "X"}, "C:1:1:6:5")
	s.check(subCmd{Op: "invoice", ID: "I", Version: 1}, "C:1:1:3:8:154:12")
	s.ok(subCmd{Op: "dispute", ID: "D", Ref: "I", Actor: "A", Amount: 154})
	s.ok(subCmd{Op: "advance", Day: 13})
	s.check(subCmd{Op: "wallet", Actor: "A"}, "0:0:0:154:154")
	s.run(subCmd{Op: "resolve", ID: "D", Actor: "A", Amount: 154}, "forbidden")
	s.ok(subCmd{Op: "resolve", ID: "D", Actor: "B", Amount: 154})
	s.ok(subCmd{Op: "export", ID: "I"})
	if s.exports != 0 {
		t.Fatal("full credit triggered funding")
	}
	s.ok(subCmd{Op: "renew", ID: "C"})
	s.check(subCmd{Op: "contract", ID: "C"}, "D:S~O:A:active:Q:-:0:2:13:14")
	s.run(subCmd{Op: "adjust", ID: "J2", Ref: "X", Units: -1, Actor: "B"}, "conflict")
	s.check(subCmd{Op: "earned", ID: "I", Day: 1}, "33:12:0:0:45")
	s.check(subCmd{Op: "earned", ID: "I", Day: 2}, "67:39:0:0:106")
	s.check(subCmd{Op: "earned", ID: "I", Day: 3}, "101:39:14:154:-14")
}

func TestSubscriptionLargeReceiptRecovery(t *testing.T) {
	s := subscriptionTest{t: t}
	s.ok(subCmd{Op: "plan", ID: "P", SKU: "K", Day: 2, Amount: 1_000_000, Tax: 10000})
	s.ok(subCmd{Op: "band", ID: "B", Ref: "P", Units: 10_000_000, Amount: 10000})
	s.activate()
	for i := 0; i < 10; i++ {
		s.ok(subCmd{Op: "event", ID: strconv.Itoa(i), Ref: "C", Day: 1, Units: 1_000_000})
	}
	s.ok(subCmd{Op: "advance", Day: 3})
	s.ok(subCmd{Op: "bill", ID: "I", Ref: "C"})
	s.ok(subCmd{Op: "deposit", ID: "D", Actor: "A", Amount: 200_000_000_000})
	s.ok(subCmd{Op: "dispute", ID: "F", Ref: "I", Actor: "A", Amount: 30_000_000_000})
	pay := subCmd{Op: "pay", ID: "X", Ref: "I", Key: "D", Amount: 180_002_000_000}
	s.run(pay, "conflict")
	s.ok(subCmd{Op: "resolve", ID: "F", Actor: "B", Amount: 20_000_000_000})
	s.check(subCmd{Op: "decision", ID: "F"}, "I:A:30000000000:resolved:20000000000:B")
	s.ok(pay)
	export := subCmd{Op: "export", ID: "I"}
	s.lose = true
	s.run(export, "deferred")
	s.ok(subCmd{Op: "sealbook", ID: "Before", Actor: "A"})
	s.lose = false
	s.ok(export)
	s.ok(export)
	_, cash := merchant(s.merchant, subCmd{Op: "balance"}, nil)
	if s.exports != 2 || cash.Rows["cash"] != "180002000000:0:180002000000:0:0:1" {
		t.Fatal(s.exports, cash)
	}
	s.ok(subCmd{Op: "sealbook", ID: "After", Actor: "A"})
	s.check(subCmd{Op: "report", ID: "Before"}, "A:3:1:200002000000:20000000000:180002000000:180002000000:0:0")
	s.check(subCmd{Op: "report", ID: "After"}, "A:3:1:200002000000:20000000000:180002000000:0:180002000000:0")
	s.check(subCmd{Op: "invoice", ID: "I"}, "C:1:1:2:10000000:200002000000:10:180002000000:20000000000:0:settled")
}
