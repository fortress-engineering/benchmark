package capital_test

import (
	"network/group/capital"
	"network/wire"
	"testing"
)

func lending(t *testing.T) *scenario {
	s := &scenario{t: t, handle: capital.Factor}
	s.fetch(command{Op: "line", ID: "F", Site: "U", Actor: "A", Amount: 1000000, Units: 9000, Tax: 100}, "charter", "unit", "U", "C:S:1000000:active", "ok")
	s.write(command{Op: "cap", ID: "D", Ref: "F", Key: "B", Amount: 1000000})
	s.rows(command{Op: "portfolio", ID: "F"}, map[string]string{})
	return s
}

func (s *scenario) propose(id, invoice, row string) {
	s.t.Helper()
	s.fetch(command{Op: "application", ID: id, Ref: "D", Key: invoice, Actor: "R"}, "sales", "receivable", invoice, row, "ok")
}

func (s *scenario) approve(id string, amount int) {
	s.t.Helper()
	s.signAfterLoss(command{Op: "approve", ID: id, Ref: "M", Amount: amount, Actor: "A"}, command{Op: "sign", ID: id, Ref: "M", Site: "U", Key: "factor", Kind: "release", Amount: amount, Actor: "A"})
}

func TestReservedLimitsAndFrozenTerms(t *testing.T) {
	s := lending(t)
	s.propose("L", "I", "S:B:1001:1001:8:0:0:0:open")
	s.propose("L2", "I2", "S:B:1001:1001:8:0:0:0:open")
	s.write(command{Op: "revise", ID: "F", Amount: 950, Units: 100, Tax: 0})
	s.reject(command{Op: "approve", ID: "L", Actor: "A", Amount: 901}, "invalid")
	s.approve("L", 900)
	s.read("facility", "F", "U:C:A:950:100:0:available:900")
	s.rows(command{Op: "loan", ID: "L", Version: 1}, map[string]string{"L": "D:I:R:1001:0:8:9000:100:900:approved"})
	s.reject(command{Op: "exposure", ID: "L"}, "conflict")
	s.reject(command{Op: "adjust", ID: "D", Amount: 899}, "exposure")
	s.write(command{Op: "adjust", ID: "D", Amount: 900})
	s.reject(command{Op: "approve", ID: "L2", Actor: "A", Amount: 51}, "limit")
	s.reject(command{Op: "approve", ID: "L2", Actor: "A", Amount: 50}, "exposure")
	s.write(command{Op: "withdraw", ID: "L", Actor: "R"})
	s.read("debtor", "D", "F:B:900:0")
	s.approve("L2", 900)
	s.write(command{Op: "freeze", ID: "F"})
	s.fetch(command{Op: "fund", ID: "L2", Ref: "W"}, "treasury", "wire", "W", "X:900:0:9:M:T:A:final", "ok")
	s.read("loan", "L2", "D:I2:R:1001:0:8:9000:100:900:live:900:W:1")
	s.read("debtor", "D", "F:B:900:900")
}

func TestChargeWaterfallAndPortfolio(t *testing.T) {
	s := lending(t)
	s.propose("L", "I", "S:B:450:450:3:50:50:50:open")
	s.approve("L", 150)
	s.fetch(command{Op: "fund", ID: "L", Ref: "W"}, "treasury", "wire", "W", "X:150:0:9:M:T:A:final", "ok")
	s.write(command{Op: "advance", Day: 4})
	s.read("exposure", "L", "150:6:50:0:0")
	collect := command{Op: "collect", ID: "C", Ref: "L"}
	s.run(collect, wire.Result{Code: "deferred"}, func(string, command) wire.Result { return wire.Result{Code: "offline"} })
	s.fetch(collect, "sales", "receivable", "I", "S:B:450:450:3:52:52:60:open", "ok")
	s.read("recovery", "C", "L:4:-:2:2:0:0")
	s.write(command{Op: "age", ID: "L"})
	s.write(command{Op: "advance", Day: 5})
	s.reject(command{Op: "recourse", ID: "R1", Ref: "L", Key: "W"}, "duplicate")
	s.fetch(command{Op: "recourse", ID: "R1", Ref: "L", Key: "W2"}, "treasury", "wire", "W2", "X:57:0:9:M:T:A:final", "ok")
	s.read("recovery", "R1", "L:5:W2:57:6:51:0")
	s.write(command{Op: "advance", Day: 7})
	s.read("exposure", "L", "99:2:52:0:0")
	s.fetch(command{Op: "collect", ID: "C2", Ref: "L"}, "sales", "receivable", "I", "S:B:450:450:3:450:450:480:paid", "ok")
	s.read("recovery", "C2", "L:7:-:398:2:99:297")
	s.write(command{Op: "release", ID: "L"})
	s.write(command{Op: "advance", Day: 10})
	s.read("exposure", "L", "0:0:450:297:0")
	s.rows(command{Op: "portfolio", ID: "F"}, map[string]string{"L": "B:released:0:0:0"})
}

func TestDisputeAccruesPastInt32(t *testing.T) {
	s := lending(t)
	s.propose("L", "I", "S:B:1000000:1000000:3:0:0:0:open")
	s.approve("L", 900000)
	s.fetch(command{Op: "fund", ID: "L", Ref: "W"}, "treasury", "wire", "W", "X:900000:0:9:M:T:A:final", "ok")
	s.write(command{Op: "advance", Day: 33})
	s.write(command{Op: "age", ID: "L"})
	s.write(command{Op: "contest", ID: "L", Actor: "R"})
	s.reject(command{Op: "writeoff", ID: "L", Actor: "M"}, "early")
	s.write(command{Op: "advance", Day: 364999})
	s.read("debtor", "D", "F:B:1000000:900000")
	s.write(command{Op: "writeoff", ID: "L", Actor: "M"})
	s.write(command{Op: "advance", Day: 365000})
	s.read("debtor", "D", "F:B:1000000:0")
	s.rows(command{Op: "portfolio", ID: "F"}, map[string]string{"L": "B:writtenoff:0:0:3285882000"})
}
