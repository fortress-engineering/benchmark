package energy_test

import (
	"testing"

	"network/group/energy"
)

func invite(s *scenario, volume, ceiling int) {
	s.t.Helper()
	c := cmd{Op: "invite", ID: "R", Site: "U", Day: 1, Actor: "Buyer", Units: volume, Amount: ceiling}
	s.ok(c, exchange{"charter", cmd{Op: "unit", ID: "U"}, "ok", "C:S:50:active"})
}

func offer(s *scenario, id string, volume, price int) {
	s.t.Helper()
	s.ok(cmd{Op: "bid", ID: id, Ref: "R", Actor: "Supplier" + id, Units: volume, Amount: price})
}

func commitRound(s *scenario, volume, price int) {
	s.t.Helper()
	invite(s, volume, price)
	offer(s, "B", volume, price)
	s.ok(cmd{Op: "clear", ID: "R", Actor: "A"})
	c := cmd{Op: "confirm", ID: "R", Actor: "C", Ref: "M"}
	signature := exchange{"charter", cmd{Op: "sign", ID: "R", Actor: "C", Ref: "M", Site: "U", Key: "grid", Kind: "procure", Amount: volume}, "lost", ""}
	s.fails(c, "deferred", signature)
	signature.code = "ok"
	s.ok(c, signature)
}

func usage(period, row string) exchange {
	return exchange{"metering", cmd{Op: "consumption", ID: period}, "ok", row}
}

func payment(id, principal, status string) exchange {
	return exchange{"treasury", cmd{Op: "wire", ID: id}, "ok", "F:" + principal + ":3:4:M:Grant:A:" + status}
}

func TestBidControlsAndMarginalPrice(t *testing.T) {
	s := scenario{t: t, handle: energy.Grid}
	s.fails(cmd{Op: "invite", ID: "R", Site: "U", Actor: "Buyer", Day: 1, Units: 1}, "invalid")
	invite(&s, 7, 20)
	s.fails(cmd{Op: "invite", ID: "R", Site: "U", Actor: "Buyer", Day: 1, Units: 1}, "duplicate")
	s.read(cmd{Op: "round", ID: "R"}, rows{"R": "U:1:Buyer:7:20:bidding:-:0"})
	s.read(cmd{Op: "book", ID: "R"}, rows{})
	s.fails(cmd{Op: "bid", ID: "X", Ref: "R", Actor: "Buyer"}, "separation")
	s.fails(cmd{Op: "bid", ID: "X", Ref: "R", Actor: "A", Amount: 21, Units: 1}, "ceiling")
	s.ok(cmd{Op: "bid", ID: "X", Ref: "R", Actor: "A", Amount: 1, Units: 1})
	s.fails(cmd{Op: "bid", ID: "Y", Ref: "R", Actor: "A"}, "duplicate")
	s.fails(cmd{Op: "clear", ID: "R", Actor: "A"}, "separation")
	s.fails(cmd{Op: "clear", ID: "R", Actor: "K"}, "short")
	s.fails(cmd{Op: "withdraw", ID: "X", Actor: "K"}, "denied")
	s.ok(cmd{Op: "withdraw", ID: "X", Actor: "A"})
	offer(&s, "L", 2, 3)
	offer(&s, "a", 3, 8)
	offer(&s, "Z", 3, 8)
	offer(&s, "B", 4, 8)
	offer(&s, "H", 1, 9)
	s.ok(cmd{Op: "clear", ID: "R", Actor: "A"})
	s.read(cmd{Op: "book", ID: "R"}, rows{
		"L": "SupplierL:2:3:2", "a": "Suppliera:3:8:1", "Z": "SupplierZ:3:8:2",
		"B": "SupplierB:4:8:2", "H": "SupplierH:1:9:0",
	})
	s.read(cmd{Op: "award", ID: "H"}, rows{"H": "R:SupplierH:1:9:rejected:0"})
	s.read(cmd{Op: "award", ID: "X"}, rows{"X": "R:A:1:1:withdrawn:0"})
	s.read(cmd{Op: "round", ID: "R"}, rows{"R": "U:1:Buyer:7:20:allocated:A:8"})
	s.fails(cmd{Op: "confirm", ID: "R", Actor: "A", Ref: "M"}, "separation")
	signature := exchange{"charter", cmd{Op: "sign", ID: "R", Actor: "K", Ref: "M", Site: "U", Key: "grid", Kind: "procure", Amount: 7}, "budget", ""}
	s.fails(cmd{Op: "confirm", ID: "R", Actor: "K", Ref: "M"}, "budget", signature)
	signature.code = "ok"
	s.ok(cmd{Op: "confirm", ID: "R", Actor: "K", Ref: "M"}, signature)
	s.ok(cmd{Op: "allocate", ID: "Line", Ref: "R", Key: "P"}, usage("P", "U:F:1:2:10:1:8:0"))
	s.ok(cmd{Op: "reconcile", ID: "R", Actor: "A", Amount: 11, Tax: 3})
	s.read(cmd{Op: "balance", ID: "R"}, rows{"R": "9:7:2:0:78:0"})
	s.fails(cmd{Op: "invoice", ID: "Pay", Ref: "L", Actor: "SupplierL", Amount: 6}, "mismatch")
	s.ok(cmd{Op: "invoice", ID: "Pay", Ref: "L", Actor: "SupplierL", Amount: 16})
	s.ok(cmd{Op: "approve", ID: "Pay", Actor: "X"})
	s.ok(cmd{Op: "settle", ID: "Pay", Ref: "W"}, payment("W", "16", "final"))
	s.fails(cmd{Op: "close", ID: "R"}, "incomplete")
	s.ok(cmd{Op: "invoice", ID: "Other", Ref: "Z", Actor: "SupplierZ", Amount: 16})
	s.ok(cmd{Op: "approve", ID: "Other", Actor: "X"})
	s.fails(cmd{Op: "settle", ID: "Other", Ref: "W"}, "duplicate")
}

func TestHighestRemainderAndZeroShare(t *testing.T) {
	s := scenario{t: t, handle: energy.Grid}
	invite(&s, 1, 5)
	offer(&s, "A", 2, 4)
	offer(&s, "B", 3, 4)
	offer(&s, "C", 1, 4)
	s.ok(cmd{Op: "clear", ID: "R", Actor: "A"})
	s.read(cmd{Op: "award", ID: "A"}, rows{"A": "R:SupplierA:2:4:rejected:0"})
	s.read(cmd{Op: "award", ID: "B"}, rows{"B": "R:SupplierB:3:4:awarded:1"})
}

func TestNegativeBalanceAndRemittance(t *testing.T) {
	s := scenario{t: t, handle: energy.Grid}
	commitRound(&s, 10, 12)
	s.fails(cmd{Op: "reconcile", ID: "R", Actor: "Buyer"}, "denied")
	s.fails(cmd{Op: "reconcile", ID: "R", Actor: "A", Amount: 11}, "invalid")
	s.fails(cmd{Op: "reconcile", ID: "R", Actor: "A", Amount: 12, Tax: 13}, "invalid")
	s.fails(cmd{Op: "reconcile", ID: "R", Actor: "A", Amount: 12}, "empty")
	s.ok(cmd{Op: "allocate", ID: "L", Ref: "R", Key: "P"}, usage("P", "U:F:1:4:12:45:1:1"))
	s.fails(cmd{Op: "allocate", ID: "D", Ref: "R", Key: "P"}, "duplicate")
	s.fails(cmd{Op: "allocate", ID: "D", Ref: "R", Key: "Q"}, "mismatch", usage("Q", "U:F:1:3:0:0:0:0"))
	s.fails(cmd{Op: "allocate", ID: "D", Ref: "R", Key: "Q"}, "duplicate", usage("Q", "U:F:1:4:0:0:0:0"))
	s.ok(cmd{Op: "remove", ID: "L"})
	s.ok(cmd{Op: "allocate", ID: "D", Ref: "R", Key: "P"}, usage("P", "U:F:1:4:12:45:1:1"))
	s.ok(cmd{Op: "allocate", ID: "E", Ref: "R", Key: "T"}, usage("T", "U:G:1:4:10:1:4:0"))
	s.ok(cmd{Op: "reconcile", ID: "R", Actor: "A", Amount: 17, Tax: 10})
	s.read(cmd{Op: "balance", ID: "R"}, rows{"R": "-24:10:0:34:-220:1"})
	s.read(cmd{Op: "line", ID: "L"}, rows{"L": "R:P:F:4:12:45:1:removed"})
	s.read(cmd{Op: "line", ID: "D"}, rows{"D": "R:P:F:4:12:45:1:settled"})
	invoice := cmd{Op: "invoice", ID: "I", Ref: "B", Actor: "SupplierB", Amount: 120}
	s.fails(invoice, "conflict")
	s.fails(cmd{Op: "countersign", ID: "R", Actor: "Buyer"}, "separation")
	s.ok(cmd{Op: "countersign", ID: "R", Actor: "X"})
	s.ok(invoice)
	s.fails(cmd{Op: "reject", ID: "I", Actor: "A"}, "denied")
	s.ok(cmd{Op: "reject", ID: "I", Actor: "Buyer"})
	invoice.ID = "J"
	s.ok(invoice)
	s.fails(cmd{Op: "invoice", ID: "K", Ref: "B", Actor: "SupplierB", Amount: 1}, "mismatch")
	s.fails(cmd{Op: "invoice", ID: "K", Ref: "B", Actor: "SupplierB", Amount: 120}, "duplicate")
	for _, actor := range []string{"SupplierB", "Buyer", "A"} {
		s.fails(cmd{Op: "approve", ID: "J", Actor: actor}, "separation")
	}
	s.ok(cmd{Op: "approve", ID: "J", Actor: "X"})
	s.read(cmd{Op: "evidence", ID: "J"}, rows{})
	s.fails(cmd{Op: "settle", ID: "J", Ref: "W"}, "waiting", payment("W", "121", "pending"))
	s.fails(cmd{Op: "settle", ID: "J", Ref: "W"}, "excess", payment("W", "121", "final"))
	s.ok(cmd{Op: "settle", ID: "J", Ref: "W"}, payment("W", "50", "final"))
	s.read(cmd{Op: "payable", ID: "J"}, rows{"J": "B:120:partial:50"})
	s.fails(cmd{Op: "settle", ID: "J", Ref: "W"}, "duplicate")
	s.fails(cmd{Op: "settle", ID: "J", Ref: "Y"}, "excess", payment("Y", "71", "final"))
	s.ok(cmd{Op: "settle", ID: "J", Ref: "Z"}, payment("Z", "70", "final"))
	s.fails(cmd{Op: "settle", ID: "J", Ref: "W"}, "conflict")
	s.read(cmd{Op: "evidence", ID: "J"}, rows{"W": "50", "Z": "70"})
	s.ok(cmd{Op: "close", ID: "R"})
	s.read(cmd{Op: "report", ID: "R"}, rows{"SupplierB": "10:120"})
}

func TestLargeAward(t *testing.T) {
	s := scenario{t: t, handle: energy.Grid}
	commitRound(&s, 1_000_000, 1_000_000)
	s.ok(cmd{Op: "allocate", ID: "L", Ref: "R", Key: "P"}, usage("P", "U:F:1:96:96000000:0:1000000:0"))
	s.ok(cmd{Op: "reconcile", ID: "R", Actor: "A", Amount: 1_000_000})
	s.read(cmd{Op: "balance", ID: "R"}, rows{"R": "96000000:1000000:95000000:0:96000000000000:0"})
	s.ok(cmd{Op: "invoice", ID: "I", Ref: "B", Actor: "SupplierB", Amount: 1_000_000_000_000})
}
