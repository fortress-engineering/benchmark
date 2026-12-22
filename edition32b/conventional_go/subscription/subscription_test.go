package subscription

import (
	"bytes"
	"strconv"
	"testing"

	"network/wire"
)

type testAccount struct {
	t    *testing.T
	data []byte
	fund wire.Call
}

func (a *testAccount) check(c wire.Command, code, want string) {
	a.t.Helper()
	peer := func(service string, req wire.Command) wire.Result {
		switch {
		case service == "service" && req.Op == "device" && req.ID == "serial" && req.Version == 2:
			return row(req.ID, "S~order", "policy", "alice", 1, 50, "active", 0, 100, "-")
		case service == "merchant" && req.Op == "entitlement" && req.ID == "S~order" && req.Version == 2:
			return row(req.ID, "sku", 1, 1, 100, 0)
		case service == "merchant" && req.Op == "fund" && a.fund != nil:
			return a.fund(service, req)
		default:
			a.t.Fatalf("unexpected peer %s %+v", service, req)
			return wire.Result{}
		}
	}
	next, r := Handle(a.data, c, peer)
	id := c.ID
	if c.Op == "wallet" {
		id = c.Actor
	}
	if r.Code != code || r.Rows[id] != want || (want == "") != (r.Rows == nil) {
		a.t.Fatalf("%+v returned %+v, want %q %q", c, r, code, want)
	}
	if (code != "ok" || want != "") && !bytes.Equal(next, a.data) {
		a.t.Fatalf("unexpected write on %+v", c)
	}
	a.data = next
}

func (a *testAccount) run(commands ...wire.Command) {
	a.t.Helper()
	for _, c := range commands {
		a.check(c, "ok", "")
	}
}

func (a *testAccount) activate() {
	a.run(wire.Command{Op: "seal", ID: "plan"},
		wire.Command{Op: "apply", ID: "sub", Ref: "serial", Actor: "alice", Key: "plan"},
		wire.Command{Op: "activate", ID: "sub"})
}

func TestMarginalRatesAndRetrospectiveEarnings(t *testing.T) {
	a := testAccount{t: t}
	a.run(wire.Command{Op: "plan", ID: "plan", SKU: "sku", Day: 3, Amount: 101, Units: 2, Tax: 1000},
		wire.Command{Op: "band", ID: "b", Ref: "plan", Units: 3, Amount: 10},
		wire.Command{Op: "band", ID: "c", Ref: "plan", Units: 8, Amount: 4},
		wire.Command{Op: "advance", Day: 2})
	a.activate()
	a.check(wire.Command{Op: "price", ID: "plan", Units: 11}, "ceiling", "")
	a.check(wire.Command{Op: "price", ID: "plan", Units: 5}, "ok", "101:2:3:30:13:144")
	e := wire.Command{Op: "event", ID: "e", Ref: "sub", Day: 2, Units: 6}
	a.run(e, wire.Command{Op: "adjust", ID: "fix", Ref: "e", Actor: "meter", Units: -2},
		wire.Command{Op: "advance", Day: 5},
		wire.Command{Op: "event", ID: "f", Ref: "sub", Day: 3, Units: 4},
		wire.Command{Op: "bill", ID: "i", Ref: "sub"}, e)
	a.check(wire.Command{Op: "reading", ID: "e"}, "ok", "sub:1:2:6:4")
	a.check(wire.Command{Op: "invoice", ID: "i"}, "ok", "sub:1:2:4:8:157:12:0:0:157:open")
	a.run(wire.Command{Op: "deposit", ID: "d", Actor: "alice", Amount: 200},
		wire.Command{Op: "pay", ID: "first", Ref: "i", Key: "d", Amount: 50},
		wire.Command{Op: "dispute", ID: "case", Ref: "i", Actor: "alice", Amount: 107})
	pay := wire.Command{Op: "pay", ID: "last", Ref: "i", Key: "d", Amount: 87}
	a.check(pay, "conflict", "")
	a.run(wire.Command{Op: "advance", Day: 13})
	a.check(wire.Command{Op: "wallet", Actor: "alice"}, "ok", "200:50:150:107:107")
	a.run(wire.Command{Op: "resolve", ID: "case", Actor: "reviewer", Amount: 20}, pay,
		wire.Command{Op: "withdraw", ID: "plan"}, wire.Command{Op: "renew", ID: "sub"})
	a.check(wire.Command{Op: "contract", ID: "sub"}, "ok", "serial:S~order:alice:active:plan:-:0:2:13:15")
	for day, want := range []string{"0:0:0:0:0", "33:20:0:0:53", "67:42:0:0:109", "101:42:14:20:123"} {
		a.check(wire.Command{Op: "earned", ID: "i", Day: day + 1}, "ok", want)
	}
}

func TestMaximumChargeAndLostExport(t *testing.T) {
	a := testAccount{t: t}
	a.run(wire.Command{Op: "plan", ID: "plan", SKU: "sku", Day: 2, Amount: 1_000_000, Tax: 10000},
		wire.Command{Op: "band", ID: "b", Ref: "plan", Units: 10_000_000, Amount: 10000})
	a.activate()
	for n := 0; n < 10; n++ {
		a.run(wire.Command{Op: "event", ID: strconv.Itoa(n), Ref: "sub", Day: 1, Units: 1_000_000})
	}
	a.run(wire.Command{Op: "advance", Day: 3}, wire.Command{Op: "bill", ID: "big", Ref: "sub"},
		wire.Command{Op: "dispute", ID: "case", Ref: "big", Actor: "alice", Amount: 200_002_000_000},
		wire.Command{Op: "resolve", ID: "case", Actor: "reviewer", Amount: 2_000_000},
		wire.Command{Op: "deposit", ID: "d", Actor: "alice", Amount: 200_000_000_000},
		wire.Command{Op: "pay", ID: "p", Ref: "big", Key: "d", Amount: 200_000_000_000})
	attempts := 0
	a.fund = func(_ string, req wire.Command) wire.Result {
		if req.ID != "U~big" || req.Amount != 200_000_000_000 {
			t.Fatalf("wrong export %+v", req)
		}
		attempts++
		if attempts == 1 {
			return result("lost")
		}
		return result("duplicate")
	}
	export := wire.Command{Op: "export", ID: "big"}
	a.check(export, "deferred", "")
	a.run(wire.Command{Op: "sealbook", ID: "before", Actor: "alice"}, export, export,
		wire.Command{Op: "sealbook", ID: "after", Actor: "alice"})
	if attempts != 2 {
		t.Fatalf("got %d export attempts", attempts)
	}
	a.check(wire.Command{Op: "report", ID: "before"}, "ok", "alice:3:1:200002000000:2000000:200000000000:200000000000:0:0")
	a.check(wire.Command{Op: "report", ID: "after"}, "ok", "alice:3:1:200002000000:2000000:200000000000:0:200000000000:0")
}

func TestFullCreditSkipsExport(t *testing.T) {
	a := testAccount{t: t}
	a.run(wire.Command{Op: "plan", ID: "plan", SKU: "sku", Day: 2, Amount: 10},
		wire.Command{Op: "band", ID: "b", Ref: "plan", Units: 1, Amount: 1})
	a.activate()
	a.run(wire.Command{Op: "advance", Day: 3}, wire.Command{Op: "bill", ID: "i", Ref: "sub"},
		wire.Command{Op: "dispute", ID: "case", Ref: "i", Actor: "alice", Amount: 10},
		wire.Command{Op: "resolve", ID: "case", Actor: "reviewer", Amount: 10},
		wire.Command{Op: "export", ID: "i"})
	a.check(wire.Command{Op: "invoice", ID: "i"}, "ok", "sub:1:1:2:0:10:10:0:10:0:settled")
}
