package capital_test

import (
	"testing"

	"network/group/capital"
	"network/wire"
)

func openLine(t *testing.T) *history {
	t.Helper()
	h := &history{t: t, handle: capital.Factor}
	h.ok(command{Op: "line", ID: "F", Site: "Unit", Actor: "Bank", Amount: 1000000, Units: 9000, Tax: 100},
		projection("charter", "unit", "Unit", "Corp:Boss:1000000:active"))
	h.ok(command{Op: "cap", ID: "C", Ref: "F", Key: "Buyer", Amount: 1000000})
	return h
}

func TestFundingAndRecovery(t *testing.T) {
	h := openLine(t)
	h.ok(command{Op: "application", ID: "L", Ref: "C", Key: "I", Actor: "Client"},
		projection("sales", "receivable", "I", "S:Buyer:900:211:5:7:10:30:open"))
	h.ok(command{Op: "revise", ID: "F", Amount: 160, Units: 5000, Tax: 0})
	h.step(command{Op: "loan", ID: "L", Version: 1}, "ok", rows{"L": "C:I:Client:211:10:5:9000:100:180:proposed"})
	h.ok(command{Op: "adjust", ID: "C", Amount: 150})
	approve := command{Op: "approve", ID: "L", Ref: "Grant", Actor: "Bank", Amount: 150}
	larger := approve
	larger.Amount = 161
	h.step(larger, "limit", nil)
	larger.Amount = 151
	h.step(larger, "exposure", nil)
	sign := contact{"charter", command{Op: "sign", ID: "L", Ref: "Grant", Site: "Unit", Actor: "Bank", Kind: "release", Key: "factor", Amount: 150}, wire.Result{Code: "lost"}}
	h.step(approve, "deferred", nil, sign)
	h.read("debtor", "C", "F:Buyer:150:0")
	sign.result.Code = "ok"
	h.ok(approve, sign)
	h.read("facility", "F", "Unit:Corp:Bank:160:5000:0:available:150")
	h.step(command{Op: "portfolio", ID: "F"}, "ok", rows{})
	h.step(command{Op: "exposure", ID: "L"}, "conflict", nil)
	h.ok(command{Op: "freeze", ID: "F"})
	h.ok(command{Op: "fund", ID: "L", Ref: "W"}, projection("treasury", "wire", "W", "Lane:150:3:12:M:G:A:final"))
	h.read("loan", "L", "C:I:Client:211:10:5:9000:100:180:live:150:W:1")
	h.read("debtor", "C", "F:Buyer:150:150")

	// A 1.5 cent daily fee rounds before multiplication. First cash leaves
	// unpaid fees, the second reduces principal, the last includes surplus.
	h.ok(command{Op: "advance", Day: 4})
	h.read("exposure", "L", "150:6:10:0:0")
	collect := command{Op: "collect", ID: "R", Ref: "L"}
	h.step(collect, "deferred", nil, contact{"sales", command{Op: "receivable", ID: "I"}, wire.Result{Code: "offline"}})
	h.ok(collect, projection("sales", "receivable", "I", "S:Buyer:900:211:5:13:14:20:open"))
	h.read("recovery", "R", "L:4:-:4:4:0:0")
	h.step(collect, "duplicate", nil)
	h.ok(command{Op: "advance", Day: 5})
	h.ok(command{Op: "collect", ID: "R2", Ref: "L"}, projection("sales", "receivable", "I", "S:Buyer:900:211:5:16:68:40:open"))
	h.read("recovery", "R2", "L:5:-:54:4:50:0")
	h.read("debtor", "C", "F:Buyer:150:100")
	h.step(command{Op: "age", ID: "L"}, "early", nil)
	h.ok(command{Op: "advance", Day: 6})
	h.ok(command{Op: "age", ID: "L"})
	h.step(command{Op: "recourse", ID: "R3", Ref: "L", Key: "W"}, "duplicate", nil)
	h.ok(command{Op: "recourse", ID: "R3", Ref: "L", Key: "W2"}, projection("treasury", "wire", "W2", "Lane:150:3:12:M:G:A:final"))
	h.read("recovery", "R3", "L:6:W2:150:1:100:49")
	h.ok(command{Op: "release", ID: "L"})
	h.ok(command{Op: "advance", Day: 7})
	h.read("exposure", "L", "0:0:68:49:0")
	h.read("debtor", "C", "F:Buyer:150:0")
	h.step(command{Op: "portfolio", ID: "F"}, "ok", rows{"L": "Buyer:released:0:0:0"})
}

func TestDisputeAccrualAndWriteOff(t *testing.T) {
	h := openLine(t)
	h.ok(command{Op: "application", ID: "L", Ref: "C", Key: "I", Actor: "Client"},
		projection("sales", "receivable", "I", "S:Buyer:1000000000:5000000000:2:999800000:4999000000:100:open"))
	h.ok(command{Op: "approve", ID: "L", Actor: "Bank", Ref: "G", Amount: 900000},
		contact{"charter", command{Op: "sign", ID: "L", Actor: "Bank", Ref: "G", Site: "Unit", Key: "factor", Kind: "release", Amount: 900000}, wire.Result{Code: "ok"}})
	h.ok(command{Op: "fund", ID: "L", Ref: "Wire"}, projection("treasury", "wire", "Wire", "Lane:900000:3:12:M:G:A:final"))
	h.ok(command{Op: "advance", Day: 3})
	h.ok(command{Op: "age", ID: "L"})
	h.ok(command{Op: "contest", ID: "L", Actor: "Client"})
	h.ok(command{Op: "advance", Day: 32})
	loss := command{Op: "writeoff", ID: "L", Actor: "Audit"}
	h.step(loss, "early", nil)
	h.ok(command{Op: "advance", Day: 364999})
	h.step(command{Op: "portfolio", ID: "F"}, "ok", rows{"L": "Buyer:disputed:900000:3284982000:0"})
	h.step(command{Op: "adjust", ID: "C", Amount: 899999}, "exposure", nil)
	h.ok(loss)
	h.ok(command{Op: "advance", Day: 365000})
	h.read("exposure", "L", "0:0:4999000000:0:3285882000")
	h.read("debtor", "C", "F:Buyer:1000000:0")
	h.step(command{Op: "portfolio", ID: "F"}, "ok", rows{"L": "Buyer:writtenoff:0:0:3285882000"})
}

func TestWithdrawalKeepsTheOldSignatureSeparate(t *testing.T) {
	h := openLine(t)
	bill := projection("sales", "receivable", "I", "S:Buyer:400:400:10:0:0:0:open")
	apply := command{Op: "application", ID: "One", Ref: "C", Key: "I", Actor: "Client"}
	h.ok(apply, bill)
	approve := command{Op: "approve", ID: "One", Actor: "Bank", Ref: "G", Amount: 300}
	sign := contact{"charter", command{Op: "sign", ID: "One", Actor: "Bank", Ref: "G", Site: "Unit", Key: "factor", Kind: "release", Amount: 300}, wire.Result{Code: "ok"}}
	h.ok(approve, sign)
	apply.ID = "Two"
	h.step(apply, "duplicate", nil)
	h.ok(command{Op: "withdraw", ID: "One", Actor: "Client"})
	h.read("debtor", "C", "F:Buyer:1000000:0")
	h.ok(apply, bill)
	approve.ID, sign.request.ID = "Two", "Two"
	sign.result.Code = "budget"
	h.step(approve, "budget", nil, sign)
	h.read("loan", "Two", "C:I:Client:400:0:10:9000:100:360:proposed:0:-:0")
}
