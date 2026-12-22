package workforce_test

import (
	"testing"

	"network/group/workforce"
)

func TestChronologyAndRemittanceReservations(t *testing.T) {
	p := &authority{t: t, handle: workforce.Payroll}
	p.check(cmd{Op: "enroll", ID: "i", Ref: "w"}, "ok", nil, p.peer("roster", cmd{Op: "worker", ID: "w"}, "ok", map[string]string{"w": "office:i:101:1:employed"}))
	p.apply(cmd{Op: "run", ID: "r", Ref: "co", Day: 1, Actor: "prep"})
	p.check(cmd{Op: "import", ID: "late", Ref: "r", Key: "l"}, "ok", nil, p.peer("roster", cmd{Op: "record", ID: "l"}, "ok", map[string]string{"l": "w:o:u:co:i:18:20:51:3:01"}))
	p.check(cmd{Op: "import", ID: "early", Ref: "r", Key: "e"}, "ok", nil, p.peer("roster", cmd{Op: "record", ID: "e"}, "ok", map[string]string{"e": "w:o:u:co:i:1:3:101:1:00"}))
	p.apply(cmd{Op: "calculate", ID: "r"}, cmd{Op: "submit", ID: "r"})
	// 101+152 first, then 51+128 with the later contract's threshold.
	slip := cmd{Op: "slip", ID: "r", Ref: "i"}
	p.read(slip, "i", "4:2:1:432:0:432:0:432")
	authorize := cmd{Op: "authorize", ID: "r", Ref: "m", Site: "u", Actor: "signer"}
	sign := cmd{Op: "sign", ID: "r", Ref: "m", Site: "u", Actor: "signer", Key: "payroll", Kind: "release", Amount: 1}
	p.check(authorize, "deferred", nil, p.peer("charter", sign, "lost", nil))
	p.check(authorize, "ok", nil, p.peer("charter", sign, "ok", nil))
	p.apply(cmd{Op: "release", ID: "one", Ref: "r", Key: "i", Amount: 200})
	p.expect(cmd{Op: "release", ID: "two", Ref: "r", Key: "i", Amount: 233}, "balance")
	p.apply(cmd{Op: "release", ID: "two", Ref: "r", Key: "i", Amount: 232}, cmd{Op: "cancel", ID: "two"})
	p.read(cmd{Op: "payment", ID: "two"}, "two", "r:i:232:cancelled:-")
	liability := cmd{Op: "liability", ID: "co"}
	p.read(liability, "r", "1:432:200:0")
	confirm := cmd{Op: "confirm", ID: "one", Ref: "wire1"}
	query := cmd{Op: "wire", ID: "wire1"}
	p.check(confirm, "waiting", nil, p.peer("treasury", query, "ok", map[string]string{"wire1": "f:199:0:1:a:m:b:sent"}))
	p.check(confirm, "mismatch", nil, p.peer("treasury", query, "ok", map[string]string{"wire1": "f:199:0:1:a:m:b:final"}))
	p.check(confirm, "deferred", nil, p.peer("treasury", query, "lost", nil))
	p.check(confirm, "ok", nil, p.peer("treasury", query, "ok", map[string]string{"wire1": "f:200:0:1:a:m:b:final"}))
	p.read(slip, "i", "4:2:1:432:0:432:200:232")
	p.apply(cmd{Op: "release", ID: "three", Ref: "r", Key: "i", Amount: 232})
	p.expect(cmd{Op: "close", ID: "r"}, "balance")
	p.expect(cmd{Op: "confirm", ID: "three", Ref: "wire1"}, "duplicate")
	p.check(cmd{Op: "confirm", ID: "three", Ref: "wire3"}, "ok", nil, p.peer("treasury", cmd{Op: "wire", ID: "wire3"}, "ok", map[string]string{"wire3": "f:232:0:1:a:m:b:final"}))
	p.apply(cmd{Op: "close", ID: "r"})
	p.read(liability, "r", "1:0:0:0")
	p.read(cmd{Op: "summary", ID: "r"}, "r", "co:1:prep:closed:1:432:0:432")
}
