package capital

import (
	"testing"

	"network/wire"
)

func importedStatement(t *testing.T) *session {
	t.Helper()
	s := &session{t: t, handle: Control}
	s.peer("treasury", wire.Command{Op: "wire", ID: "W"}, "ok", "Corridor:250:0:5:Maker:M:Bank:final")
	s.ok(wire.Command{Op: "import", ID: "W", Actor: "Clerk"})
	s.read("statement", "W", "1:Corridor:250:Maker:Clerk:unmatched:0:0:-250")
	return s
}

func TestCrossBookReconciliation(t *testing.T) {
	s := importedStatement(t)
	advance := wire.Command{Op: "evidence", ID: "A", Ref: "W", Kind: "advance", Key: "K", Actor: "Clerk"}
	loan := wire.Command{Op: "loan", ID: "K"}
	s.peer("factor", loan, "ok", "S:I:Trader:405:4:4:7500:100:300:approved:250:-:0")
	s.run(advance, "waiting")
	s.peer("factor", loan, "ok", "S:I:Trader:405:4:4:7500:100:300:released:250:W:1")
	s.ok(advance)
	s.read("statement", "W", "1:Corridor:250:Maker:Clerk:matched:1:250:0")
	duty := wire.Command{Op: "evidence", ID: "B", Ref: "W", Kind: "duty", Key: "K", Actor: "Clerk"}
	s.peer("customs", wire.Command{Op: "payment", ID: "K"}, "ok", "Declaration:W:240:Broker")
	s.ok(duty)
	s.read("statement", "W", "1:Corridor:250:Maker:Clerk:flagged:2:490:240")
	s.ok(wire.Command{Op: "open", ID: "C", Ref: "W", Actor: "I", Day: 2}, wire.Command{Op: "advance", Day: 3})
	s.run(wire.Command{Op: "escalate", ID: "C", Actor: "Maker"}, "early")
	s.ok(wire.Command{Op: "advance", Day: 5}, wire.Command{Op: "escalate", ID: "C", Actor: "J"})
	s.read("case", "C", "W:J:3:escalated")
	s.rows(wire.Command{Op: "queue"}, map[string]string{"C": "W:3:2"})
	resolve := wire.Command{Op: "resolve", ID: "C", Actor: "J"}
	s.run(resolve, "variance")
	s.ok(wire.Command{Op: "reject", ID: "C", Ref: "B", Actor: "J"})
	s.read("statement", "W", "1:Corridor:250:Maker:Clerk:investigating:1:250:0")
	duty.ID = "B2"
	s.run(duty, "duplicate")
	s.ok(resolve)
	s.rows(wire.Command{Op: "queue"}, map[string]string{})
	s.run(wire.Command{Op: "approve", ID: "W", Actor: "J"}, "separation")
	verify := wire.Command{Op: "approve", ID: "W", Actor: "Approver"}
	s.run(verify, "remedy")
	s.run(wire.Command{Op: "action", ID: "B", Actor: "Clerk", Ref: "T"}, "separation")
	s.ok(wire.Command{Op: "action", ID: "B", Actor: "Third", Ref: "T"}, verify)
	s.read("ticket", "T", "B:Third:1")
	s.read("proof", "B", "W:duty:K:240:referred:J")
	s.ok(wire.Command{Op: "propose", ID: "P", Actor: "Author"})
	s.read("register", "P", "1:Author:1:1:250:proposed")
	s.run(wire.Command{Op: "import", ID: "N", Actor: "Clerk"}, "pending")
	seal := wire.Command{Op: "seal", ID: "P", Actor: "Auditor", Ref: "M", Site: "U"}
	signature := wire.Command{Op: "sign", ID: "P", Actor: "Auditor", Ref: "M", Site: "U", Key: "control", Kind: "audit", Amount: 1}
	s.peer("charter", signature, "lost", "")
	s.run(seal, "deferred")
	s.rows(wire.Command{Op: "period"}, map[string]string{"current": "1:5:P"})
	s.peer("charter", signature, "ok", "")
	s.ok(seal)
	s.rows(wire.Command{Op: "period"}, map[string]string{"current": "2:5:-"})
	s.run(wire.Command{Op: "import", ID: "W", Actor: "Clerk"}, "duplicate")
	s.run(wire.Command{Op: "propose", ID: "P2", Actor: "Author"}, "empty")
	s.rows(wire.Command{Op: "history", ID: "P"}, map[string]string{"A": "W:advance:250:accepted", "B": "W:duty:240:referred"})
}

func TestTwoPostingsNeverMatchBySum(t *testing.T) {
	s := importedStatement(t)
	s.ok(wire.Command{Op: "open", ID: "C", Ref: "W", Actor: "I", Day: 1})
	pay := wire.Command{Op: "evidence", ID: "A", Ref: "W", Kind: "payroll", Key: "K", Actor: "Clerk"}
	payment := wire.Command{Op: "payment", ID: "K"}
	s.peer("payroll", payment, "ok", "R:N:150:pending:-")
	s.run(pay, "waiting")
	s.peer("payroll", payment, "ok", "R:N:150:paid:W")
	s.ok(pay)
	recourse := wire.Command{Op: "evidence", ID: "B", Ref: "W", Kind: "recourse", Key: "K", Actor: "Clerk"}
	recovery := wire.Command{Op: "recovery", ID: "K"}
	s.peer("factor", recovery, "ok", "A:5:-:100:10:90:0")
	s.run(recourse, "mismatch")
	s.peer("factor", recovery, "ok", "A:5:W:100:10:90:0")
	s.ok(recourse)
	s.read("statement", "W", "1:Corridor:250:Maker:Clerk:investigating:2:250:0")
	s.run(wire.Command{Op: "resolve", ID: "C", Actor: "I"}, "variance")
}
