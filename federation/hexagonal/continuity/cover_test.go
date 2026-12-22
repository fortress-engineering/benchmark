package continuity_test

import (
	"network/group/continuity"
	"network/wire"
	"testing"
)

func (h *history) signAfterLoss(c, sign cmd) {
	h.t.Helper()
	h.check(c, "deferred", nil, exchange{"charter", sign, wire.Result{Code: "lost"}})
	h.do(c, exchange{"charter", sign, wire.Result{Code: "ok"}})
}

func (h *history) insure() {
	h.t.Helper()
	h.do(cmd{Op: "quote", ID: "p", Site: "u", Actor: "uw", Amount: 100, Tax: 5000, Units: 10},
		projection("charter", "unit", "u", "co:s:5000:active"))
	h.signAfterLoss(cmd{Op: "bind", ID: "p", Actor: "manager", Ref: "m", Day: 1},
		cmd{Op: "sign", ID: "p", Ref: "m", Site: "u", Actor: "manager", Key: "cover", Kind: "procure", Amount: 100})
}

func TestArbitrationAndAggregateLimit(t *testing.T) {
	h := history{t: t, handle: continuity.Cover}
	h.insure()
	h.read("policy", "p", "u:uw:100:5000:10:bound:1:1")
	for _, id := range []string{"x", "y", "z"} {
		h.do(cmd{Op: "notify", ID: id, Ref: "p", Key: id, Actor: "owner"},
			projection("outage", "finding", id, "asset:u:1:24:0:5:300"))
	}
	h.check(cmd{Op: "notify", ID: "n", Ref: "p", Key: "x", Actor: "uw"}, "duplicate", nil)
	h.do(cmd{Op: "adjust", ID: "x", Actor: "adj", Amount: 106})
	h.do(cmd{Op: "respond", ID: "x", Actor: "owner", Kind: "object"})
	h.read("exposure", "p", "51:0:49")
	h.do(cmd{Op: "adjust", ID: "y", Actor: "adj", Amount: 206})
	h.check(cmd{Op: "history", ID: "y"}, "ok", rows{"1": "adj:206:101:49"})
	h.do(cmd{Op: "adjust", ID: "z", Actor: "adj", Amount: 300})
	h.do(cmd{Op: "respond", ID: "z", Actor: "owner", Kind: "agree"})
	h.check(cmd{Op: "authorize", ID: "z", Actor: "auth", Ref: "m"}, "empty", nil)
	h.do(cmd{Op: "clear", ID: "z"})
	h.check(cmd{Op: "arbitrate", ID: "x", Actor: "adj", Kind: "revise"}, "separation", nil)
	h.do(cmd{Op: "arbitrate", ID: "x", Actor: "judge", Kind: "revise"})
	h.read("claim", "x", "p:x:owner:reopened:adj:0:0:1")
	h.read("exposure", "p", "49:0:51")
	h.do(cmd{Op: "adjust", ID: "x", Actor: "new", Amount: 85})
	h.check(cmd{Op: "history", ID: "x"}, "ok", rows{"1": "adj:106:51:51", "2": "new:85:40:40"})
	h.do(cmd{Op: "respond", ID: "x", Actor: "owner", Kind: "object"})
	h.do(cmd{Op: "arbitrate", ID: "x", Actor: "adj", Kind: "uphold"})
	h.do(cmd{Op: "respond", ID: "y", Actor: "owner", Kind: "object"})
	h.do(cmd{Op: "arbitrate", ID: "y", Actor: "judge", Kind: "deny"})
	h.read("exposure", "p", "40:0:60")
	h.signAfterLoss(cmd{Op: "authorize", ID: "x", Actor: "auth", Ref: "n"},
		cmd{Op: "sign", ID: "p/x", Ref: "n", Actor: "auth", Site: "u", Key: "cover", Kind: "receive", Amount: 40})
	h.do(cmd{Op: "advance", Day: 32})
	h.do(cmd{Op: "lapse", ID: "p"})
	h.check(cmd{Op: "close", ID: "p"}, "pending", nil)
	apply := cmd{Op: "apply", ID: "x", Ref: "w"}
	h.check(apply, "waiting", nil, projection("treasury", "wire", "w", "f:45:2:50:m:r:a:pending"))
	h.check(apply, "excess", nil, projection("treasury", "wire", "w", "f:45:2:50:m:r:a:final"))
	h.do(apply, projection("treasury", "wire", "w", "f:15:2:50:m:r:a:final"))
	h.read("claim", "x", "p:x:owner:partial:new:25:15:2")
	h.read("exposure", "p", "25:15:60")
	h.check(apply, "duplicate", nil)
	apply.Ref = "v"
	h.do(apply, projection("treasury", "wire", "v", "f:25:2:50:m:r:a:final"))
	h.do(cmd{Op: "close", ID: "p"})
	h.check(cmd{Op: "payments", ID: "x"}, "ok", rows{"w": "15", "v": "25"})
	h.read("statement", "p", "3:1:40:60:915")
}

func TestLateNotificationAndWithdrawal(t *testing.T) {
	h := history{t: t, handle: continuity.Cover}
	h.insure()
	notify := cmd{Op: "notify", ID: "c", Ref: "p", Key: "e", Actor: "owner"}
	finding := projection("outage", "finding", "e", "asset:u:24:25:0:0:40")
	h.check(notify, "early", nil, finding)
	h.do(cmd{Op: "advance", Day: 32})
	h.do(cmd{Op: "lapse", ID: "p"})
	h.check(notify, "uncovered", nil, projection("outage", "finding", "e", "a:u:25:26:0:0:40"))
	h.check(notify, "late", nil, projection("outage", "finding", "e", "a:u:23:24:0:0:40"))
	h.do(notify, finding)
	h.read("loss", "c", "asset:24:25:0:40")
	h.do(cmd{Op: "adjust", ID: "c", Actor: "adj", Amount: 40})
	h.do(cmd{Op: "withdraw", ID: "c", Actor: "owner"})
	h.read("exposure", "p", "0:0:100")
	h.do(cmd{Op: "close", ID: "p"})
	h.read("statement", "p", "1:0:0:100:40")
}
