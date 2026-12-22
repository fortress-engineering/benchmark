package capital

import (
	"testing"

	"network/wire"
)

func proposedLoan(t *testing.T) *session {
	t.Helper()
	s := &session{t: t, handle: Factor}
	s.peer("charter", wire.Command{Op: "unit", ID: "U"}, "ok", "Co:Boss:500:active")
	s.ok(wire.Command{Op: "line", ID: "F", Site: "U", Actor: "Bank", Amount: 500, Units: 7500, Tax: 100},
		wire.Command{Op: "cap", ID: "S", Ref: "F", Key: "Buyer", Amount: 400})
	s.peer("sales", wire.Command{Op: "receivable", ID: "I"}, "ok", "Q:Buyer:405:405:4:4:4:4:open")
	s.ok(wire.Command{Op: "application", ID: "A", Ref: "S", Key: "I", Actor: "Trader"})
	s.rows(wire.Command{Op: "loan", ID: "A", Version: 1}, map[string]string{"A": "S:I:Trader:405:4:4:7500:100:300:proposed"})
	s.read("loan", "A", "S:I:Trader:405:4:4:7500:100:300:proposed:0:-:0")
	return s
}

func fundedLoan(t *testing.T) *session {
	t.Helper()
	s := proposedLoan(t)
	s.ok(wire.Command{Op: "revise", ID: "F", Amount: 500, Units: 1, Tax: 0})
	sign := wire.Command{Op: "sign", ID: "A", Actor: "Bank", Ref: "M", Site: "U", Key: "factor", Kind: "release", Amount: 250}
	approve := wire.Command{Op: "approve", ID: "A", Actor: "Bank", Ref: "M", Amount: 250}
	s.peer("charter", sign, "lost", "")
	s.run(approve, "deferred")
	s.read("debtor", "S", "F:Buyer:400:0")
	s.peer("charter", sign, "ok", "")
	s.ok(approve, wire.Command{Op: "freeze", ID: "F"})
	s.read("debtor", "S", "F:Buyer:400:250")
	s.rows(wire.Command{Op: "portfolio", ID: "F"}, map[string]string{})
	s.peer("treasury", wire.Command{Op: "wire", ID: "W"}, "ok", "Route:250:0:5:Maker:M:Bank:final")
	s.ok(wire.Command{Op: "fund", ID: "A", Ref: "W"})
	s.read("facility", "F", "U:Co:Bank:500:1:0:frozen:250")
	return s
}

func TestPriorityAndRetry(t *testing.T) {
	s := fundedLoan(t)
	// 2.50 rounds to 3 per day. A small receipt leaves 5 unpaid.
	s.ok(wire.Command{Op: "advance", Day: 4})
	s.read("exposure", "A", "250:9:4:0:0")
	invoice := wire.Command{Op: "receivable", ID: "I"}
	collect := wire.Command{Op: "collect", ID: "P", Ref: "A"}
	s.peer("sales", invoice, "offline", "")
	s.run(collect, "deferred")
	s.read("exposure", "A", "250:9:4:0:0")
	s.peer("sales", invoice, "ok", "Q:Buyer:405:405:4:8:8:8:open")
	s.ok(collect)
	s.read("recovery", "P", "A:4:-:4:4:0:0")
	s.run(wire.Command{Op: "age", ID: "A"}, "early")
	s.ok(wire.Command{Op: "advance", Day: 5}, wire.Command{Op: "age", ID: "A"})
	s.read("exposure", "A", "250:8:8:0:0")
	s.run(wire.Command{Op: "recourse", ID: "P", Ref: "A", Key: "X"}, "duplicate")
	s.run(wire.Command{Op: "recourse", ID: "R", Ref: "A", Key: "W"}, "duplicate")
	s.peer("treasury", wire.Command{Op: "wire", ID: "X"}, "ok", "Route:109:1:15:Maker:M:Bank:final")
	s.ok(wire.Command{Op: "recourse", ID: "R", Ref: "A", Key: "X"})
	s.read("recovery", "R", "A:5:X:109:8:101:0")
	s.read("debtor", "S", "F:Buyer:400:149")
	s.ok(wire.Command{Op: "advance", Day: 7})
	s.rows(wire.Command{Op: "portfolio", ID: "F"}, map[string]string{"A": "Buyer:overdue:149:2:0"})
	s.peer("sales", invoice, "ok", "Q:Buyer:405:405:4:405:405:405:paid")
	s.ok(wire.Command{Op: "collect", ID: "End", Ref: "A"}, wire.Command{Op: "release", ID: "A"}, wire.Command{Op: "advance", Day: 99})
	s.read("recovery", "End", "A:7:-:397:2:149:246")
	s.read("exposure", "A", "0:0:405:246:0")
	s.read("loan", "A", "S:I:Trader:405:4:4:7500:100:300:released:250:W:1")
	s.rows(wire.Command{Op: "portfolio", ID: "F"}, map[string]string{"A": "Buyer:released:0:0:0"})
}

func TestDisputeAndLoss(t *testing.T) {
	s := fundedLoan(t)
	s.ok(wire.Command{Op: "advance", Day: 34}, wire.Command{Op: "age", ID: "A"}, wire.Command{Op: "contest", ID: "A", Actor: "Trader"})
	s.run(wire.Command{Op: "adjust", ID: "S", Amount: 249}, "exposure")
	s.run(wire.Command{Op: "writeoff", ID: "A", Actor: "Bank"}, "separation")
	loss := wire.Command{Op: "writeoff", ID: "A", Actor: "Third"}
	s.run(loss, "early")
	s.ok(wire.Command{Op: "advance", Day: 35}, loss, wire.Command{Op: "advance", Day: 365000})
	s.read("exposure", "A", "0:0:4:0:352")
	s.rows(wire.Command{Op: "portfolio", ID: "F"}, map[string]string{"A": "Buyer:writtenoff:0:0:352"})
	s.read("debtor", "S", "F:Buyer:400:0")
}

func TestLongDelinquencyUsesWideAmounts(t *testing.T) {
	l := loan{Status: "disputed", Rate: 100, PrincipalDue: 900_000, LastApplied: 1}
	if got := l.feeDue(365_000); got != 3_284_991_000 {
		t.Fatalf("fee through day 364999 = %d", got)
	}
}

func TestLimitsAndWithdrawal(t *testing.T) {
	s := proposedLoan(t)
	approve := wire.Command{Op: "approve", ID: "A", Ref: "M", Actor: "Bank", Amount: 301}
	s.run(approve, "invalid")
	approve.Amount = 300
	s.ok(wire.Command{Op: "adjust", ID: "S", Amount: 299})
	s.run(approve, "exposure")
	s.ok(wire.Command{Op: "adjust", ID: "S", Amount: 300})
	s.peer("charter", wire.Command{Op: "sign", ID: "A", Actor: "Bank", Ref: "M", Site: "U", Key: "factor", Kind: "release", Amount: 300}, "ok", "")
	s.ok(approve)
	s.run(wire.Command{Op: "revise", ID: "F", Amount: 299, Units: 100}, "limit")
	s.ok(wire.Command{Op: "withdraw", ID: "A", Actor: "Trader"})
	s.read("debtor", "S", "F:Buyer:300:0")
	s.run(wire.Command{Op: "application", ID: "A", Ref: "S", Key: "I", Actor: "Trader"}, "duplicate")
}
