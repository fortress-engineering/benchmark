package capital_test

import (
	"testing"

	"network/group/capital"
	"network/wire"
)

func TestConflictingUsesAndAttestation(t *testing.T) {
	h := history{t: t, handle: capital.Control}
	intake := command{Op: "import", ID: "W", Actor: "Recon"}
	h.ok(intake, projection("treasury", "wire", "W", "Route:500:3:12:Maker:G:A:final"))
	h.read("statement", "W", "1:Route:500:Maker:Recon:unmatched:0:0:-500")
	payroll := command{Op: "evidence", ID: "E", Ref: "W", Kind: "payroll", Key: "K", Actor: "Recon"}
	h.step(payroll, "waiting", nil, projection("payroll", "payment", "K", "R:Person:500:pending:-"))
	h.ok(payroll, projection("payroll", "payment", "K", "R:Person:500:paid:W"))
	h.read("statement", "W", "1:Route:500:Maker:Recon:matched:1:500:0")
	duty := command{Op: "evidence", ID: "D", Ref: "W", Kind: "duty", Key: "K", Actor: "Recon"}
	h.ok(duty, projection("customs", "payment", "K", "Dec:W:100:Clerk"))
	h.read("statement", "W", "1:Route:500:Maker:Recon:flagged:2:600:100")
	h.ok(command{Op: "open", ID: "I", Ref: "W", Actor: "First", Day: 2})
	escalate := command{Op: "escalate", ID: "I", Actor: "Next"}
	h.ok(command{Op: "advance", Day: 3})
	h.step(escalate, "early", nil)
	h.ok(command{Op: "advance", Day: 5})
	h.ok(escalate)
	h.step(command{Op: "queue"}, "ok", rows{"I": "W:3:2"})
	h.read("case", "I", "W:Next:3:escalated")
	resolve := command{Op: "resolve", ID: "I", Actor: "Next"}
	h.step(resolve, "variance", nil)
	h.step(command{Op: "reject", ID: "I", Ref: "D", Actor: "First"}, "denied", nil)
	h.ok(command{Op: "reject", ID: "I", Ref: "D", Actor: "Next"})
	h.read("statement", "W", "1:Route:500:Maker:Recon:investigating:1:500:0")
	duty.ID = "Repeat"
	h.step(duty, "duplicate", nil)
	h.ok(resolve)
	h.step(command{Op: "queue"}, "ok", rows{})
	h.step(command{Op: "approve", ID: "W", Actor: "Next"}, "separation", nil)
	approve := command{Op: "approve", ID: "W", Actor: "Boss"}
	h.step(approve, "remedy", nil)
	h.ok(command{Op: "action", ID: "D", Actor: "Fix", Ref: "T"})
	h.read("proof", "D", "W:duty:K:100:referred:Next")
	h.read("ticket", "T", "D:Fix:1")
	h.step(command{Op: "approve", ID: "W", Actor: "First"}, "separation", nil)
	h.ok(approve)
	h.ok(command{Op: "propose", ID: "Close", Actor: "Prep"})
	h.read("register", "Close", "1:Prep:1:1:500:proposed")
	h.step(command{Op: "history", ID: "Close"}, "conflict", nil)
	h.step(command{Op: "import", ID: "W2", Actor: "Recon"}, "pending", nil)
	h.step(command{Op: "seal", ID: "Close", Actor: "Recon", Site: "Site", Ref: "G"}, "separation", nil)
	seal := command{Op: "seal", ID: "Close", Actor: "Audit", Site: "Site", Ref: "G"}
	sign := contact{"charter", command{Op: "sign", ID: "Close", Actor: "Audit", Site: "Site", Ref: "G", Key: "control", Kind: "audit", Amount: 1}, wire.Result{Code: "lost"}}
	h.step(seal, "deferred", nil, sign)
	h.step(command{Op: "period"}, "ok", rows{"current": "1:5:Close"})
	sign.result.Code = "ok"
	h.ok(seal, sign)
	h.step(command{Op: "period"}, "ok", rows{"current": "2:5:-"})
	h.step(intake, "duplicate", nil)
	h.ok(command{Op: "import", ID: "W2", Actor: "Recon"}, projection("treasury", "wire", "W2", "Route:900:3:20:Maker:G:A:final"))
	h.step(command{Op: "history", ID: "Close"}, "ok", rows{"E": "W:payroll:500:accepted", "D": "W:duty:100:referred"})
}

func TestFinancingEvidenceAndZeroVariance(t *testing.T) {
	h := history{t: t, handle: capital.Control}
	h.ok(command{Op: "import", ID: "W", Actor: "R"}, projection("treasury", "wire", "W", "Route:500:3:12:M:G:A:final"))
	advance := command{Op: "evidence", ID: "E", Ref: "W", Actor: "R", Kind: "advance", Key: "L"}
	h.step(advance, "waiting", nil, projection("factor", "loan", "L", "C:I:Client:500:0:5:9000:100:450:approved:300:-:0"))
	h.ok(advance, projection("factor", "loan", "L", "C:I:Client:500:0:5:9000:100:450:live:300:W:1"))
	h.read("statement", "W", "1:Route:500:M:R:flagged:1:300:-200")
	recourse := command{Op: "evidence", ID: "Q", Ref: "W", Actor: "R", Kind: "recourse", Key: "Payment"}
	h.step(recourse, "mismatch", nil, projection("factor", "recovery", "Payment", "L2:3:-:200:4:190:6"))
	h.ok(recourse, projection("factor", "recovery", "Payment", "L2:3:W:200:4:190:6"))
	h.read("statement", "W", "1:Route:500:M:R:flagged:2:500:0")
	h.ok(command{Op: "open", ID: "I", Ref: "W", Actor: "Investigator", Day: 3})
	h.step(command{Op: "resolve", ID: "I", Actor: "Investigator"}, "variance", nil)
}
