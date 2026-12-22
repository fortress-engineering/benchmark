package adapter

import (
	"bytes"
	"testing"

	"network/wire"
)

type rentalHistory struct {
	t                          *testing.T
	state, warehouse, merchant []byte
	lose                       bool
	pastDue                    bool
	calls                      int
}

func (h *rentalHistory) call(service string, c wire.Command) wire.Result {
	h.calls++
	var result wire.Result
	switch service {
	case "warehouse":
		h.warehouse, result = Warehouse(h.warehouse, c, nil)
	case "merchant":
		h.merchant, result = Merchant(h.merchant, c, nil)
	case "sales":
		if c != (wire.Command{Op: "account", ID: "B"}) {
			h.t.Fatalf("unexpected account request %+v", c)
		}
		due := 0
		if h.pastDue {
			due = 1
		}
		result = wire.Result{Code: "ok", Rows: map[string]string{"B": row("USD", 100, 5, "active", 10, due, 0)}}
	default:
		h.t.Fatal(service)
	}
	if h.lose && result.Code == "ok" {
		return wire.Result{Code: "lost"}
	}
	return result
}

func (h *rentalHistory) run(c wire.Command, code string) map[string]string {
	h.t.Helper()
	h.calls = 0
	next, result := Rental(h.state, c, h.call)
	if result.Code != code || h.calls > 1 {
		h.t.Fatalf("%+v: got %+v (%d calls), want %s", c, result, h.calls, code)
	}
	if (code != "ok" || result.Rows != nil) && !bytes.Equal(next, h.state) {
		h.t.Fatalf("%+v changed state", c)
	}
	h.state = next
	return result.Rows
}

func (h *rentalHistory) expect(op, id, want string) {
	h.t.Helper()
	rows := h.run(wire.Command{Op: op, ID: id}, "ok")
	if len(rows) != 1 || rows[id] != want {
		h.t.Fatalf("%s %s: got %v, want %s", op, id, rows, want)
	}
}

func (h *rentalHistory) recover(c wire.Command) {
	h.t.Helper()
	h.lose = true
	h.run(c, "deferred")
	h.lose = false
	h.run(c, "ok")
	if h.calls != 1 {
		h.t.Fatal("missing recovery call")
	}
	h.run(c, "ok")
	if h.calls != 0 {
		h.t.Fatal("contacted peer after acknowledgement")
	}
}

func commissionedRental(t *testing.T) *rentalHistory {
	h := &rentalHistory{t: t}
	for _, c := range []wire.Command{
		{Op: "site", ID: "S", Units: 10},
		{Op: "receive", ID: "X", Site: "S", SKU: "tool", Units: 1},
		{Op: "receive", ID: "Y", Site: "S", SKU: "part", Units: 2},
	} {
		if result := h.call("warehouse", c); result.Code != "ok" {
			t.Fatal(result)
		}
	}
	h.run(wire.Command{Op: "class", ID: "C", SKU: "tool", Units: 6, Amount: 100, Tax: 2, Day: 30}, "ok")
	h.run(wire.Command{Op: "acquire", ID: "A", Ref: "C", Site: "S", Actor: "keeper"}, "ok")
	h.recover(wire.Command{Op: "reserve", ID: "A"})
	h.recover(wire.Command{Op: "commission", ID: "A"})
	return h
}

func TestRentalLateReturnAndSettlement(t *testing.T) {
	h := commissionedRental(t)
	h.run(wire.Command{Op: "renter", ID: "R", Ref: "B", Day: 30, Amount: 100}, "ok")
	h.run(wire.Command{Op: "deposit", ID: "D", Ref: "R", Amount: 100}, "ok")
	h.run(wire.Command{Op: "rate", ID: "T", Ref: "C", Units: 2, Amount: 10, Tax: 3}, "ok")
	h.run(wire.Command{Op: "book", ID: "K", Ref: "A", Key: "T", Actor: "R", Day: 1, Units: 2}, "ok")
	h.run(wire.Command{Op: "extend", ID: "K", Units: 1}, "ok")
	h.expect("wallet", "R", "B:30:100:100:30:70:0")
	pickup := wire.Command{Op: "pickup", ID: "K", Actor: "R"}
	h.pastDue = true
	h.run(pickup, "credit")
	h.pastDue = false
	h.run(wire.Command{Op: "advance", Day: 2}, "ok")
	h.run(pickup, "ok")
	h.run(wire.Command{Op: "advance", Day: 5}, "ok")
	h.run(wire.Command{Op: "extend", ID: "K", Units: -1}, "late")
	h.run(wire.Command{Op: "return", ID: "K", Actor: "keeper", Units: 10}, "ok")
	h.expect("asset", "A", "C:S:keeper:awaiting:1:1:10:0")
	h.run(wire.Command{Op: "advance", Day: 6}, "ok")
	h.run(wire.Command{Op: "assess", ID: "K", Kind: "damage", Amount: 7, Actor: "I"}, "ok")
	h.expect("invoice", "K", "30:40:12:7:89:30:0:59")
	h.expect("wallet", "R", "B:30:100:70:0:70:59")
	if h.run(wire.Command{Op: "lien", ID: "R"}, "ok")["K"] != "59:1" {
		t.Fatal("wrong debt age")
	}
	h.run(wire.Command{Op: "settle", ID: "K"}, "balance")
	h.run(wire.Command{Op: "pay", ID: "P", Ref: "K", Amount: 60, Actor: "R"}, "invalid")
	h.run(wire.Command{Op: "pay", ID: "P", Ref: "K", Amount: 59, Actor: "R"}, "ok")
	h.recover(wire.Command{Op: "settle", ID: "K"})
	h.expect("performance", "A", "89:89:89:0:81:8")
	if cash := h.call("merchant", wire.Command{Op: "balance"}).Rows["cash"]; cash != "89:0:89:0:0:1" {
		t.Fatal(cash)
	}
}

func TestRentalDepreciationDuringRepairAndAfterDisposal(t *testing.T) {
	h := commissionedRental(t)
	h.run(wire.Command{Op: "inspect", ID: "A", Actor: "I", Kind: "fail"}, "ok")
	h.run(wire.Command{Op: "work", ID: "J", Ref: "A", Actor: "tech", SKU: "part", Units: 2, Amount: 15}, "ok")
	h.recover(wire.Command{Op: "secure", ID: "J"})
	h.recover(wire.Command{Op: "install", ID: "J", Actor: "tech"})
	h.run(wire.Command{Op: "advance", Day: 3}, "ok")
	h.run(wire.Command{Op: "snapshot", ID: "before", Site: "S"}, "ok")
	h.run(wire.Command{Op: "certify", ID: "J", Actor: "tech", Kind: "pass"}, "forbidden")
	h.run(wire.Command{Op: "certify", ID: "J", Actor: "I", Kind: "fail"}, "ok")
	h.run(wire.Command{Op: "advance", Day: 4}, "ok")
	h.run(wire.Command{Op: "retire", ID: "A", Actor: "I", Amount: 40}, "ok")
	h.run(wire.Command{Op: "advance", Day: 20}, "ok")
	h.run(wire.Command{Op: "snapshot", ID: "after", Site: "S"}, "ok")
	h.expect("capital", "before", "S:3:1:100:32:68:0")
	h.expect("capital", "after", "S:20:0:0:0:0:-11")
	h.expect("performance", "A", "0:0:0:15:49:-64")
	for day, want := range map[int]string{1: "100:0:100:0:0", 3: "100:32:68:0:0", 4: "100:49:51:40:-11", 20: "100:49:51:40:-11"} {
		if got := h.run(wire.Command{Op: "value", ID: "A", Day: day}, "ok")["A"]; got != want {
			t.Errorf("day %d: %s, want %s", day, got, want)
		}
	}
}
