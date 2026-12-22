package capital_test

import (
	"network/group/capital"
	"network/wire"
	"testing"
)

func (s *scenario) statement(id string) {
	s.t.Helper()
	s.fetch(command{Op: "import", ID: id, Actor: "R"}, "treasury", "wire", id, "F:100:0:9:M:T:A:final", "ok")
}

func TestExceptionRemedyAndPeriodIsolation(t *testing.T) {
	s := &scenario{t: t, handle: capital.Control}
	s.reject(command{Op: "propose", ID: "C", Actor: "P"}, "empty")
	s.statement("W")
	s.read("statement", "W", "1:F:100:M:R:unmatched:0:0:-100")
	s.fetch(command{Op: "evidence", ID: "E", Ref: "W", Kind: "advance", Key: "L", Actor: "R"}, "factor", "loan", "L", "D:I:S:123:0:4:9000:10:110:live:100:W:1", "ok")
	s.read("statement", "W", "1:F:100:M:R:matched:1:100:0")
	s.fetch(command{Op: "evidence", ID: "D", Ref: "W", Kind: "duty", Key: "L", Actor: "R"}, "customs", "payment", "L", "X:W:80:M", "ok")
	s.read("statement", "W", "1:F:100:M:R:flagged:2:180:80")
	s.write(command{Op: "open", ID: "K", Ref: "W", Actor: "I", Day: 2})
	s.write(command{Op: "advance", Day: 3})
	s.reject(command{Op: "escalate", ID: "K", Actor: "J"}, "early")
	s.write(command{Op: "advance", Day: 5})
	s.write(command{Op: "escalate", ID: "K", Actor: "J"})
	s.rows(command{Op: "queue"}, map[string]string{"K": "W:3:2"})
	s.reject(command{Op: "resolve", ID: "K", Actor: "J"}, "variance")
	s.reject(command{Op: "reject", ID: "K", Ref: "D", Actor: "I"}, "denied")
	s.write(command{Op: "reject", ID: "K", Ref: "D", Actor: "J"})
	s.read("statement", "W", "1:F:100:M:R:investigating:1:100:0")
	s.reject(command{Op: "resolve", ID: "K", Actor: "I"}, "denied")
	s.write(command{Op: "resolve", ID: "K", Actor: "J"})
	s.rows(command{Op: "queue"}, map[string]string{})
	s.reject(command{Op: "approve", ID: "W", Actor: "J"}, "separation")
	s.reject(command{Op: "approve", ID: "W", Actor: "A"}, "remedy")
	s.reject(command{Op: "action", ID: "D", Actor: "J", Ref: "T"}, "separation")
	s.write(command{Op: "action", ID: "D", Actor: "B", Ref: "T"})
	s.read("ticket", "T", "D:B:1")
	s.read("proof", "D", "W:duty:L:80:referred:J")
	s.reject(command{Op: "approve", ID: "W", Actor: "I"}, "separation")
	s.write(command{Op: "approve", ID: "W", Actor: "A"})
	s.write(command{Op: "propose", ID: "C", Actor: "P"})
	s.reject(command{Op: "import", ID: "Z", Actor: "R"}, "pending")
	s.read("register", "C", "1:P:1:1:100:proposed")
	s.reject(command{Op: "seal", ID: "C", Actor: "R"}, "separation")
	s.signAfterLoss(command{Op: "seal", ID: "C", Actor: "A", Ref: "G", Site: "U"}, command{Op: "sign", ID: "C", Actor: "A", Ref: "G", Site: "U", Kind: "audit", Key: "control", Amount: 1})
	s.rows(command{Op: "period"}, map[string]string{"current": "2:5:-"})
	s.reject(command{Op: "import", ID: "W", Actor: "R"}, "duplicate")
	s.statement("Z")
	s.reject(command{Op: "evidence", ID: "Y", Ref: "Z", Kind: "duty", Key: "L", Actor: "R"}, "duplicate")
	s.fetch(command{Op: "evidence", ID: "Y", Ref: "Z", Kind: "recourse", Key: "Q", Actor: "R"}, "factor", "recovery", "Q", "L:5:Z:100:20:70:10", "ok")
	s.rows(command{Op: "history", ID: "C"}, map[string]string{"E": "W:advance:100:accepted", "D": "W:duty:80:referred"})
}

func TestInvestigationIntakeAndAbandonedClose(t *testing.T) {
	s := &scenario{t: t, handle: capital.Control}
	s.statement("W")
	s.write(command{Op: "open", ID: "K", Ref: "W", Actor: "I", Day: 1})
	proof := command{Op: "evidence", ID: "E", Ref: "W", Actor: "R", Kind: "payroll", Key: "P"}
	s.fetch(proof, "payroll", "payment", "P", "X:T:100:pending:-", "waiting")
	s.fetch(proof, "payroll", "payment", "P", "X:T:100:paid:Z", "mismatch")
	s.run(proof, wire.Result{Code: "missing"}, func(string, command) wire.Result { return wire.Result{Code: "missing"} })
	s.fetch(proof, "payroll", "payment", "P", "X:T:100:paid:W", "ok")
	s.read("statement", "W", "1:F:100:M:R:investigating:1:100:0")
	s.write(command{Op: "resolve", ID: "K", Actor: "I"})
	s.write(command{Op: "approve", ID: "W", Actor: "A"})
	s.write(command{Op: "propose", ID: "C", Actor: "P"})
	s.write(command{Op: "abandon", ID: "C", Actor: "P"})
	s.statement("Z")
	s.reject(command{Op: "propose", ID: "C2", Actor: "P"}, "incomplete")
	s.read("register", "C", "1:P:1:0:100:abandoned")
	s.reject(command{Op: "history", ID: "C"}, "conflict")
}
