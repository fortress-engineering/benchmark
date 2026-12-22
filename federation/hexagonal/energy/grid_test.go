package energy

import (
	"testing"

	"network/wire"
)

func (h *history) exchange(c command, service string, expected command, response wire.Result, want string) {
	h.t.Helper()
	called := false
	h.peer = func(name string, actual command) wire.Result {
		called = true
		if name != service || actual != expected {
			h.t.Fatalf("got %s %+v, want %s %+v", name, actual, service, expected)
		}
		return response
	}
	h.check(c, want, nil)
	h.peer = nil
	if !called {
		h.t.Fatal("expected peer call")
	}
}

func (h *history) invite(volume, price int) {
	h.t.Helper()
	invite := command{Op: "invite", ID: "R", Site: "U", Day: 1, Units: volume, Amount: price, Actor: "Buyer"}
	h.exchange(invite, "charter", command{Op: "unit", ID: "U"}, wire.Result{Code: "ok", Rows: rows{"U": "C:S:1:active"}}, "ok")
}

func (h *history) confirm(volume int) {
	h.t.Helper()
	c := command{Op: "confirm", ID: "R", Actor: "Signer", Ref: "M"}
	sign := command{Op: "sign", ID: "R", Actor: "Signer", Ref: "M", Key: "grid", Site: "U", Kind: "procure", Amount: volume}
	h.exchange(c, "charter", sign, wire.Result{Code: "offline"}, "deferred")
	h.exchange(c, "charter", sign, wire.Result{Code: "lost"}, "deferred")
	h.exchange(c, "charter", sign, wire.Result{Code: "disputed"}, "disputed")
	h.exchange(c, "charter", sign, wire.Result{Code: "ok"}, "ok")
}

func (h *history) allocate(id, period, row, want string) {
	h.t.Helper()
	h.exchange(command{Op: "allocate", ID: id, Ref: "R", Key: period}, "metering", command{Op: "consumption", ID: period}, wire.Result{Code: "ok", Rows: rows{period: row}}, want)
}

func TestUniformPriceAndRemainders(t *testing.T) {
	h := history{t: t, handle: Grid}
	h.check(command{Op: "invite", ID: "R", Site: "U", Day: 0, Units: 1, Amount: 1}, "invalid", nil)
	h.invite(7, 10)
	h.read("round", "R", rows{"R": "U:1:Buyer:7:10:bidding:-:0"})
	h.check(command{Op: "bid", ID: "A", Ref: "R", Actor: "Buyer"}, "separation", nil)
	h.ok(command{Op: "bid", ID: "Z", Ref: "R", Actor: "Auctioneer", Amount: 1, Units: 7})
	h.ok(command{Op: "withdraw", ID: "Z", Actor: "Auctioneer"})
	h.ok(command{Op: "bid", ID: "L", Ref: "R", Actor: "Cheap", Amount: 2, Units: 2})
	h.check(command{Op: "bid", ID: "X", Ref: "R", Actor: "Cheap"}, "duplicate", nil)
	h.check(command{Op: "clear", ID: "R", Actor: "Cheap"}, "separation", nil)
	h.check(command{Op: "clear", ID: "R", Actor: "Auctioneer"}, "short", nil)
	for id, volume := range map[string]int{"a": 1, "A": 1, "b": 3, "C": 3} {
		h.ok(command{Op: "bid", ID: id, Ref: "R", Actor: "S" + id, Amount: 9, Units: volume})
	}
	h.ok(command{Op: "bid", ID: "H", Ref: "R", Actor: "High", Amount: 10, Units: 4})
	h.ok(command{Op: "clear", ID: "R", Actor: "Auctioneer"})
	h.read("book", "R", rows{"L": "Cheap:2:2:2", "A": "SA:1:9:1", "a": "Sa:1:9:0", "b": "Sb:3:9:2", "C": "SC:3:9:2", "H": "High:4:10:0"})
	h.read("round", "R", rows{"R": "U:1:Buyer:7:10:allocated:Auctioneer:9"})
	h.read("award", "a", rows{"a": "R:Sa:1:9:rejected:0"})
	h.read("award", "Z", rows{"Z": "R:Auctioneer:7:1:withdrawn:0"})
	h.check(command{Op: "confirm", ID: "R", Actor: "Auctioneer", Ref: "M"}, "separation", nil)
	h.confirm(7)
	h.check(command{Op: "reconcile", ID: "R", Actor: "Buyer"}, "denied", nil)
	h.check(command{Op: "reconcile", ID: "R", Actor: "Auctioneer", Amount: 8}, "invalid", nil)
	h.check(command{Op: "reconcile", ID: "R", Actor: "Auctioneer", Amount: 9}, "empty", nil)
	h.allocate("X", "P", "U:F:1:5:4:2:1:1", "ok")
	h.check(command{Op: "allocate", ID: "Y", Ref: "R", Key: "P"}, "duplicate", nil)
	h.allocate("Y", "Q", "U:F:1:4:0:8:0:0", "mismatch")
	h.allocate("Y", "Q", "U:F:1:5:0:8:0:0", "duplicate")
	h.ok(command{Op: "remove", ID: "X"})
	h.allocate("Y", "P", "U:F:1:5:4:2:1:1", "ok")
	h.allocate("Z", "Q", "U:G:1:5:0:12:0:0", "ok")
	h.ok(command{Op: "reconcile", ID: "R", Actor: "Auctioneer", Amount: 13, Tax: 5})
	h.read("balance", "R", rows{"R": "-10:7:0:17:-22:1"})
	h.read("line", "X", rows{"X": "R:P:F:5:4:2:1:removed"})
	h.read("line", "Y", rows{"Y": "R:P:F:5:4:2:1:settled"})
	h.check(command{Op: "invoice", ID: "I", Ref: "L", Actor: "Cheap", Amount: 18}, "conflict", nil)
	h.check(command{Op: "countersign", ID: "R", Actor: "Buyer"}, "separation", nil)
	h.ok(command{Op: "countersign", ID: "R", Actor: "Other"})
	h.check(command{Op: "invoice", ID: "I", Ref: "L", Actor: "Cheap", Amount: 4}, "mismatch", nil)
	h.ok(command{Op: "invoice", ID: "I", Ref: "L", Actor: "Cheap", Amount: 18})
}

func TestShortfallAndRemittance(t *testing.T) {
	h := history{t: t, handle: Grid}
	h.invite(1000000, 1000000)
	h.ok(command{Op: "bid", ID: "B", Ref: "R", Actor: "Supplier", Amount: 1000000, Units: 1000000})
	h.ok(command{Op: "clear", ID: "R", Actor: "Auctioneer"})
	h.confirm(1000000)
	h.allocate("L", "P", "U:F:1:96:96000000:0:1000000:0", "ok")
	h.ok(command{Op: "reconcile", ID: "R", Actor: "Auctioneer", Amount: 1000000, Tax: 1})
	h.read("balance", "R", rows{"R": "96000000:1000000:95000000:0:96000000000000:0"})
	inv := command{Op: "invoice", ID: "I", Ref: "B", Actor: "Supplier", Amount: 1000000000000}
	h.ok(inv)
	h.ok(command{Op: "reject", ID: "I", Actor: "Buyer"})
	inv.ID = "J"
	h.ok(inv)
	inv.ID = "K"
	inv.Amount = 1
	h.check(inv, "mismatch", nil)
	for _, actor := range []string{"Buyer", "Auctioneer", "Supplier"} {
		h.check(command{Op: "approve", ID: "J", Actor: actor}, "separation", nil)
	}
	h.ok(command{Op: "approve", ID: "J", Actor: "Auditor"})
	h.read("evidence", "J", rows{})
	settle := func(id, principal, status, want string) {
		t.Helper()
		h.exchange(command{Op: "settle", ID: "J", Ref: id}, "treasury", command{Op: "wire", ID: id}, wire.Result{Code: "ok", Rows: rows{id: "F:" + principal + ":1:4:M:X:A:" + status}}, want)
	}
	settle("W", "10", "pending", "waiting")
	settle("W", "10", "final", "ok")
	h.check(command{Op: "settle", ID: "J", Ref: "W"}, "duplicate", nil)
	h.read("payable", "J", rows{"J": "B:1000000000000:partial:10"})
	h.check(command{Op: "close", ID: "R"}, "incomplete", nil)
	settle("X", "999999999991", "final", "excess")
	settle("Y", "999999999990", "final", "ok")
	h.read("evidence", "J", rows{"W": "10", "Y": "999999999990"})
	h.ok(command{Op: "close", ID: "R"})
	h.read("report", "R", rows{"Supplier": "1000000:1000000000000"})
}

func TestFailClosed(t *testing.T) {
	h := history{t: t, handle: Grid}
	h.invite(1, 1)
	damaged := append([]byte(nil), h.previous...)
	damaged[1] ^= 1
	for _, bad := range [][]byte{[]byte("{}"), damaged} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("corruption silently accepted")
				}
			}()
			Grid(bad, command{Op: "round", ID: "R"}, nil)
		}()
	}
}
