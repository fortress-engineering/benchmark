package adapter

import (
	"bytes"
	"network/wire"
	"testing"
)

func TestSubscriptionRevenueAndRecovery(t *testing.T) {
	var state, merchant []byte
	funds := 0
	peer := func(name string, c wire.Command) wire.Result {
		switch {
		case name == "service" && c == (wire.Command{Op: "device", ID: "d"}):
			return wire.Result{Code: "ok", Rows: map[string]string{"d": "S~o:p:A:1:50:active:0:500:-"}}
		case name == "merchant" && c == (wire.Command{Op: "entitlement", ID: "S~o"}):
			return wire.Result{Code: "ok", Rows: map[string]string{"S~o": "x:1:1:20:0"}}
		case name == "merchant" && c == (wire.Command{Op: "fund", ID: "U~i", Amount: 132}):
			funds++
			var reply wire.Result
			merchant, reply = Merchant(merchant, c, nil)
			if funds == 1 && reply.Code == "ok" {
				return wire.Result{Code: "lost"}
			}
			if funds != 2 || reply.Code != "duplicate" {
				t.Fatal(funds, reply)
			}
			return reply
		default:
			t.Fatal(name, c)
			return wire.Result{}
		}
	}
	run := func(c wire.Command, want string) {
		t.Helper()
		next, r := Subscription(state, c, peer)
		key := c.ID
		if c.Op == "wallet" {
			key = c.Actor
		}
		got := r.Code
		if r.Rows != nil {
			got = r.Rows[key]
		}
		if got != want || (r.Code != "ok" || r.Rows != nil) && !bytes.Equal(next, state) {
			t.Fatalf("%+v gave %+v, want %s and consistent snapshot", c, r, want)
		}
		state = next
	}
	run(wire.Command{Op: "plan", ID: "p", SKU: "x", Day: 3, Amount: 101, Units: 2, Tax: 1000}, "ok")
	run(wire.Command{Op: "band", ID: "b1", Ref: "p", Units: 3, Amount: 10}, "ok")
	run(wire.Command{Op: "band", ID: "b1", Ref: "p", Units: 5, Amount: 4}, "duplicate")
	run(wire.Command{Op: "band", ID: "b2", Ref: "p", Units: 5, Amount: 4}, "ok")
	run(wire.Command{Op: "seal", ID: "p"}, "ok")
	run(wire.Command{Op: "apply", ID: "s", Ref: "d", Key: "p", Actor: "A"}, "ok")
	run(wire.Command{Op: "activate", ID: "s"}, "ok")
	e := wire.Command{Op: "event", ID: "a", Ref: "s", Day: 1, Units: 5}
	run(e, "ok")
	run(wire.Command{Op: "adjust", ID: "j", Ref: "a", Actor: "B", Units: -1}, "ok")
	run(wire.Command{Op: "advance", Day: 3}, "ok")
	run(wire.Command{Op: "event", ID: "b", Ref: "s", Day: 3, Units: 4}, "ceiling")
	run(wire.Command{Op: "event", ID: "b", Ref: "s", Day: 3, Units: 3}, "ok")
	run(wire.Command{Op: "advance", Day: 4}, "ok")
	run(wire.Command{Op: "bill", ID: "i", Ref: "s"}, "ok")
	run(e, "ok")
	run(wire.Command{Op: "invoice", ID: "i", Version: 1}, "s:1:1:3:7:152:11")
	run(wire.Command{Op: "deposit", ID: "d", Actor: "A", Amount: 200_000_000_000}, "ok")
	run(wire.Command{Op: "pay", ID: "first", Ref: "i", Key: "d", Amount: 32}, "ok")
	run(wire.Command{Op: "dispute", ID: "q", Ref: "i", Actor: "A", Amount: 40}, "ok")
	payment := wire.Command{Op: "pay", ID: "last", Ref: "i", Key: "d", Amount: 100}
	run(payment, "conflict")
	run(wire.Command{Op: "advance", Day: 12}, "ok")
	run(wire.Command{Op: "wallet", Actor: "A"}, "200000000000:32:199999999968:120:120")
	run(wire.Command{Op: "resolve", ID: "q", Actor: "A", Amount: 20}, "forbidden")
	run(wire.Command{Op: "resolve", ID: "q", Actor: "B", Amount: 20}, "ok")
	run(payment, "ok")
	run(wire.Command{Op: "renew", ID: "s"}, "ok")
	run(wire.Command{Op: "earned", ID: "i", Day: 2}, "67:20:0:0:87")
	run(wire.Command{Op: "earned", ID: "i", Day: 3}, "101:38:13:20:119")
	export := wire.Command{Op: "export", ID: "i"}
	run(export, "deferred")
	run(wire.Command{Op: "sealbook", ID: "prior", Actor: "A"}, "ok")
	run(export, "ok")
	run(export, "ok")
	run(wire.Command{Op: "report", ID: "prior"}, "A:12:1:152:20:132:132:0:0")
	run(wire.Command{Op: "advance", Day: 15}, "ok")
	run(wire.Command{Op: "bill", ID: "z", Ref: "s"}, "ok")
	run(wire.Command{Op: "dispute", ID: "full", Ref: "z", Actor: "A", Amount: 111}, "ok")
	run(wire.Command{Op: "resolve", ID: "full", Actor: "B", Amount: 111}, "ok")
	run(wire.Command{Op: "export", ID: "z"}, "ok")
	run(wire.Command{Op: "sealbook", ID: "after", Actor: "A"}, "ok")
	run(wire.Command{Op: "report", ID: "after"}, "A:15:2:263:131:132:0:132:0")
	if funds != 2 {
		t.Fatal(funds)
	}
}
