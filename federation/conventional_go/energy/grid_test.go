package energy_test

import (
	"bytes"
	"testing"

	"network/group/energy"
	"network/wire"
)

func TestMeterToGrid(t *testing.T) {
	m := history{t: t, handle: energy.Metering}
	m.peer(command{Op: "install", ID: "m", Ref: "f", Actor: "op", Amount: 20}, "ok", "outage", command{Op: "facility", ID: "f"}, "ok", "a:u:c:2:k:operating:0")
	m.step(command{Op: "packet", ID: "a", Ref: "m", Day: 1, Amount: 12}, "ok")
	m.step(command{Op: "window", ID: "w", Ref: "m", Day: 1, Units: 1}, "ok")
	m.step(command{Op: "propose", ID: "w", Actor: "op"}, "ok")
	g := history{t: t, handle: energy.Grid}
	g.invite(10)
	g.bid("A", 10, 5)
	g.commit(10)
	readMeter := func(service string, c command) wire.Result {
		if service != "metering" || c != (command{Op: "consumption", ID: "w"}) {
			t.Fatalf("unexpected request %s %+v", service, c)
		}
		before := bytes.Clone(m.state)
		next, reply := energy.Metering(m.state, c, nil)
		if !bytes.Equal(before, next) {
			t.Fatal("peer read changed metering state")
		}
		return reply
	}
	line := command{Op: "allocate", ID: "l", Ref: "r", Key: "w"}
	g.check(line, "conflict", nil, readMeter)
	m.step(command{Op: "seal", ID: "w", Actor: "reviewer"}, "ok")
	g.check(line, "ok", nil, readMeter)
	g.step(command{Op: "reconcile", ID: "r", Actor: "auc", Amount: 7}, "ok")
	g.read(command{Op: "balance", ID: "r"}, "12:10:2:0:64:0")
}

func TestVoidPreservesWithdrawnBids(t *testing.T) {
	h := history{t: t, handle: energy.Grid}
	h.invite(1)
	h.bid("A", 1, 1)
	h.bid("B", 1, 2)
	h.step(command{Op: "withdraw", ID: "A", Actor: "sA"}, "ok")
	h.step(command{Op: "void", ID: "r", Actor: "sB"}, "denied")
	h.step(command{Op: "void", ID: "r", Actor: "buyer"}, "ok")
	h.read(command{Op: "round", ID: "r"}, "u:1:buyer:1:1000000:cancelled:-:0")
	h.read(command{Op: "award", ID: "A"}, "r:sA:1:1:withdrawn:0")
	h.read(command{Op: "award", ID: "B"}, "r:sB:1:2:rejected:0")
}

func (h *history) invite(volume int) {
	h.t.Helper()
	h.peer(command{Op: "invite", ID: "r", Site: "u", Actor: "buyer", Day: 1, Units: volume, Amount: 1_000_000},
		"ok", "charter", command{Op: "unit", ID: "u"}, "ok", "c:s:1000000:active")
}

func (h *history) bid(id string, volume, price int) {
	h.t.Helper()
	h.step(command{Op: "bid", ID: id, Ref: "r", Actor: "s" + id, Units: volume, Amount: price}, "ok")
}

func (h *history) commit(volume int) {
	h.t.Helper()
	h.step(command{Op: "clear", ID: "r", Actor: "auc"}, "ok")
	h.step(command{Op: "confirm", ID: "r", Actor: "auc"}, "separation")
	confirm := command{Op: "confirm", ID: "r", Actor: "signer", Ref: "mandate"}
	signature := command{Op: "sign", ID: "r", Actor: "signer", Ref: "mandate", Site: "u", Key: "grid", Kind: "procure", Amount: volume}
	h.peer(confirm, "deferred", "charter", signature, "lost", "")
	h.peer(confirm, "ok", "charter", signature, "ok", "")
}

func TestMarginalPriceAndRemainders(t *testing.T) {
	h := history{t: t, handle: energy.Grid}
	h.step(command{Op: "invite", Site: "u", ID: "r", Day: 0}, "invalid")
	h.invite(5)
	h.step(command{Op: "bid", ID: "x", Ref: "r", Actor: "buyer"}, "separation")
	h.bid("x", 1, 1)
	h.step(command{Op: "bid", ID: "y", Ref: "r", Actor: "sx"}, "duplicate")
	h.step(command{Op: "clear", ID: "r", Actor: "sx"}, "separation")
	h.step(command{Op: "clear", ID: "r", Actor: "auc"}, "short")
	h.step(command{Op: "withdraw", ID: "x", Actor: "sx"}, "ok")
	h.check(command{Op: "book", ID: "r"}, "ok", map[string]string{}, nil)
	h.bid("cheap", 1, 2)
	h.bid("d", 3, 4)
	h.bid("a", 1, 4)
	h.bid("B", 1, 4)
	h.bid("A", 3, 4)
	h.bid("high", 8, 5)
	h.step(command{Op: "clear", ID: "r", Actor: "shigh"}, "separation")
	h.commit(5)
	h.read(command{Op: "round", ID: "r"}, "u:1:buyer:5:1000000:committed:auc:4")
	h.check(command{Op: "book", ID: "r"}, "ok", map[string]string{
		"cheap": "scheap:1:2:1", "d": "sd:3:4:1", "A": "sA:3:4:2", "a": "sa:1:4:0", "B": "sB:1:4:1", "high": "shigh:8:5:0",
	}, nil)
	h.read(command{Op: "award", ID: "a"}, "r:sa:1:4:rejected:0")
	h.read(command{Op: "award", ID: "x"}, "r:sx:1:1:withdrawn:0")
	h.read(command{Op: "award", ID: "cheap"}, "r:scheap:1:2:awarded:1")

	unequal := history{t: t, handle: energy.Grid}
	unequal.invite(7)
	unequal.bid("Z", 4, 7)
	unequal.bid("A", 6, 7)
	unequal.commit(7)
	unequal.read(command{Op: "award", ID: "Z"}, "r:sZ:4:7:awarded:3")
	unequal.read(command{Op: "award", ID: "A"}, "r:sA:6:7:awarded:4")
}

func (h *history) allocate(id, key, value, code string) {
	h.t.Helper()
	h.peer(command{Op: "allocate", ID: id, Ref: "r", Key: key}, code, "metering", command{Op: "consumption", ID: key}, "ok", value)
}

func (h *history) transfer(invoice, id, value, code string) {
	h.t.Helper()
	h.peer(command{Op: "settle", ID: invoice, Ref: id}, code, "treasury", command{Op: "wire", ID: id}, "ok", value)
}

func TestProvisionalExportAndRemittance(t *testing.T) {
	h := history{t: t, handle: energy.Grid}
	h.invite(10)
	h.bid("A", 2, 2)
	h.bid("B", 8, 5)
	h.commit(10)
	reconcile := command{Op: "reconcile", ID: "r", Actor: "auc", Amount: 8, Tax: 4}
	h.step(command{Op: "reconcile", ID: "r", Actor: "buyer"}, "denied")
	h.step(command{Op: "reconcile", ID: "r", Actor: "auc", Amount: 4}, "invalid")
	h.step(reconcile, "empty")
	h.allocate("old", "p", "u:f:1:4:0:25:0:1", "ok")
	h.step(command{Op: "allocate", ID: "l", Ref: "r", Key: "p"}, "duplicate")
	h.allocate("l", "q", "u:f:1:3:0:25:0:0", "mismatch")
	h.allocate("l", "q", "u:f:1:4:0:25:0:0", "duplicate")
	h.step(command{Op: "remove", ID: "old"}, "ok")
	h.allocate("l", "p", "u:f:1:4:0:25:0:1", "ok")
	h.allocate("m", "q", "u:g:1:4:6:1:3:0", "ok")
	h.step(reconcile, "ok")
	h.read(command{Op: "balance", ID: "r"}, "-20:10:0:30:-70:1")
	h.read(command{Op: "line", ID: "m"}, "r:q:g:4:6:1:0:settled")
	h.step(command{Op: "remove", ID: "l"}, "conflict")
	invoice := command{Op: "invoice", ID: "i", Ref: "A", Actor: "sA", Amount: 10}
	h.step(invoice, "conflict")
	h.step(command{Op: "countersign", ID: "r", Actor: "buyer"}, "separation")
	h.step(command{Op: "countersign", ID: "r", Actor: "other"}, "ok")
	h.step(command{Op: "invoice", ID: "x", Ref: "A", Actor: "other"}, "denied")
	h.step(invoice, "ok")
	h.step(command{Op: "invoice", ID: "x", Ref: "A", Actor: "sA", Amount: 4}, "mismatch")
	h.step(command{Op: "reject", ID: "i", Actor: "buyer"}, "ok")
	invoice.ID = "j"
	h.step(invoice, "ok")
	for _, actor := range []string{"buyer", "auc", "sA"} {
		h.step(command{Op: "approve", ID: "j", Actor: actor}, "separation")
	}
	h.step(command{Op: "approve", ID: "j", Actor: "other"}, "ok")
	h.transfer("j", "W", "f:12:0:3:m:k:a:pending", "waiting")
	h.transfer("j", "W", "f:6:1:3:m:k:a:final", "ok")
	h.read(command{Op: "payable", ID: "j"}, "A:10:partial:6")
	h.transfer("j", "Y", "f:5:0:3:m:k:a:final", "excess")
	h.transfer("j", "X", "f:4:0:3:m:k:a:final", "ok")
	h.check(command{Op: "evidence", ID: "j"}, "ok", map[string]string{"W": "6", "X": "4"}, nil)
	h.step(command{Op: "close", ID: "r"}, "incomplete")
	h.step(command{Op: "invoice", ID: "k", Ref: "B", Actor: "sB", Amount: 40}, "ok")
	h.step(command{Op: "approve", ID: "k", Actor: "other"}, "ok")
	h.step(command{Op: "settle", ID: "k", Ref: "W"}, "duplicate")
	h.transfer("k", "Z", "f:40:1:3:m:k:a:final", "ok")
	h.step(command{Op: "close", ID: "r"}, "ok")
	h.check(command{Op: "report", ID: "r"}, "ok", map[string]string{"sA": "2:10", "sB": "8:40"}, nil)
	h.read(command{Op: "balance", ID: "r"}, "-20:10:0:30:-70:1")
}

func TestLargeImportAndInvoice(t *testing.T) {
	h := history{t: t, handle: energy.Grid}
	h.invite(1_000_000)
	h.bid("A", 1_000_000, 1_000_000)
	h.commit(1_000_000)
	h.allocate("l", "p", "u:f:1:96:96000000:0:1000000:0", "ok")
	h.step(command{Op: "reconcile", ID: "r", Actor: "auc", Amount: 1_000_000}, "ok")
	h.read(command{Op: "balance", ID: "r"}, "96000000:1000000:95000000:0:96000000000000:0")
	h.step(command{Op: "invoice", ID: "i", Ref: "A", Actor: "sA", Amount: 1_000_000_000_000}, "ok")
	h.read(command{Op: "payable", ID: "i"}, "A:1000000000000:pending:0")
}
