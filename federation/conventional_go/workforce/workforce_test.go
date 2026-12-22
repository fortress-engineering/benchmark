package workforce_test

import (
	"bytes"
	"maps"
	"testing"

	"network/group/workforce"
	"network/wire"
)

type cmd = wire.Command

type authority struct {
	t        *testing.T
	handle   wire.Handler
	previous []byte
}

func (a *authority) check(c cmd, code string, expected map[string]string, call wire.Call) {
	a.t.Helper()
	before := bytes.Clone(a.previous)
	calls := 0
	next, res := a.handle(a.previous, c, func(service string, req cmd) wire.Result {
		calls++
		if calls != 1 || call == nil {
			a.t.Fatalf("unexpected contact %s %+v", service, req)
		}
		return call(service, req)
	})
	if call != nil && calls != 1 {
		a.t.Fatalf("%+v missed peer request", c)
	}
	if res.Code != code || (res.Rows == nil) != (expected == nil) || !maps.Equal(res.Rows, expected) {
		a.t.Fatalf("%+v returned %+v, want %s %#v", c, res, code, expected)
	}
	if !bytes.Equal(before, a.previous) {
		a.t.Fatal("input overwritten")
	}
	if (code != "ok" || expected != nil) && !bytes.Equal(before, next) {
		a.t.Fatal("failed command or read changed state")
	}
	a.previous = next
}

func (a *authority) expect(c cmd, code string) {
	a.t.Helper()
	a.check(c, code, nil, nil)
}

func (a *authority) apply(commands ...cmd) {
	a.t.Helper()
	for _, c := range commands {
		a.expect(c, "ok")
	}
}

func (a *authority) read(c cmd, id, expected string) {
	a.t.Helper()
	a.check(c, "ok", map[string]string{id: expected}, nil)
}

func (a *authority) peer(service string, want cmd, code string, values map[string]string) wire.Call {
	return func(to string, req cmd) wire.Result {
		if to != service || req != want {
			a.t.Fatalf("contact %s %+v, want %s %+v", to, req, service, want)
		}
		return wire.Result{Code: code, Rows: values}
	}
}

func newRoster(t *testing.T) *authority {
	a := &authority{t: t, handle: workforce.Roster}
	c := cmd{Op: "office", ID: "o", Ref: "u", Actor: "mgr", Amount: 1}
	unit := cmd{Op: "unit", ID: "u"}
	a.check(c, "deferred", nil, a.peer("charter", unit, "offline", nil))
	a.check(c, "ok", nil, a.peer("charter", unit, "ok", map[string]string{"u": "co:lead:100:active"}))
	a.apply(cmd{Op: "person", ID: "w", Ref: "o", Actor: "id", Amount: 101, Units: 1})
	return a
}

func (a *authority) offer(id, worker string, start, duration int) {
	a.t.Helper()
	a.apply(cmd{Op: "shift", ID: id, Ref: "o", Day: start, Units: duration, Kind: "k"}, cmd{Op: "offer", ID: id, Ref: worker})
}

func TestApprovalRetryAndClippedPayroll(t *testing.T) {
	a := newRoster(t)
	a.apply(cmd{Op: "skill", ID: "sk", Ref: "w", Day: 7, Kind: "k"}, cmd{Op: "holiday", ID: "o", Day: 8})
	a.offer("s", "w", 167, 5)
	publish := cmd{Op: "publish", ID: "s", Actor: "mgr"}
	a.expect(publish, "credential")
	a.apply(cmd{Op: "skill", ID: "more", Ref: "w", Day: 8, Kind: "k"}, publish,
		cmd{Op: "revise", ID: "w", Amount: 300, Units: 40}, cmd{Op: "holiday", ID: "o", Day: 7})
	a.read(cmd{Op: "duty", ID: "s", Version: 1}, "s", "o:k:167:172:w:published")
	a.read(cmd{Op: "duty", ID: "s"}, "s", "o:k:167:172:w:published:101:1")
	a.apply(cmd{Op: "advance", Day: 168}, cmd{Op: "enter", ID: "s", Actor: "id"})
	a.read(cmd{Op: "time", ID: "s"}, "s", "168:0:0:0")
	a.apply(cmd{Op: "suspend", ID: "w"}, cmd{Op: "advance", Day: 174}, cmd{Op: "exit", ID: "s", Actor: "id"})
	a.read(cmd{Op: "time", ID: "s"}, "s", "168:172:4:3")
	approve := cmd{Op: "approve", ID: "s", Ref: "m", Actor: "mgr"}
	sign := cmd{Op: "sign", ID: "s", Ref: "m", Actor: "mgr", Site: "u", Key: "roster", Kind: "employ", Amount: 4}
	a.check(approve, "deferred", nil, a.peer("charter", sign, "lost", nil))
	a.apply(cmd{Op: "amend", ID: "s", Actor: "id", Day: 168, Units: 3})
	changed := sign
	changed.Amount = 3
	a.check(approve, "disputed", nil, a.peer("charter", changed, "disputed", nil))
	a.apply(cmd{Op: "amend", ID: "s", Actor: "id", Day: 168, Units: 4})
	a.check(approve, "ok", nil, a.peer("charter", sign, "ok", nil))
	a.read(cmd{Op: "record", ID: "s", Version: 1}, "s", "w:o:u:co:id:168:172:101:1")
	a.read(cmd{Op: "record", ID: "s"}, "s", "w:o:u:co:id:168:172:101:1:0111")
	a.read(cmd{Op: "week", ID: "w", Day: 1}, "s", "1:0")
	a.read(cmd{Op: "week", ID: "w", Day: 2}, "s", "3:3")

	p := &authority{t: t, handle: workforce.Payroll}
	roster := func(service string, c cmd) wire.Result {
		if service != "roster" {
			t.Fatalf("unexpected %s", service)
		}
		next, reply := a.handle(a.previous, c, nil)
		if !bytes.Equal(next, a.previous) {
			t.Fatal("roster projection changed payload")
		}
		return reply
	}
	p.check(cmd{Op: "enroll", ID: "id", Ref: "w", Tax: 5000, Amount: 1}, "ok", nil, roster)
	p.apply(cmd{Op: "run", ID: "r", Ref: "co", Day: 2, Actor: "prep"})
	verify := cmd{Op: "verify", ID: "r", Ref: "id"}
	p.check(verify, "ok", map[string]string{"r": "0:1:0:0"}, roster)
	p.check(cmd{Op: "import", ID: "x", Ref: "r", Key: "s"}, "ok", nil, roster)
	p.read(cmd{Op: "source", ID: "x"}, "x", "r:s:id:169:172:101:1:111:included")
	p.check(verify, "ok", map[string]string{"r": "1:0:0:0"}, roster)
	calc := cmd{Op: "calculate", ID: "r"}
	p.apply(cmd{Op: "block", ID: "id"})
	p.expect(calc, "blocked")
	p.apply(cmd{Op: "unblock", ID: "id"}, calc, cmd{Op: "change", ID: "id"})
	// Gross = 3*202 + 2*51. Withhold half of the remaining 707 cents.
	p.read(cmd{Op: "slip", ID: "r", Ref: "id", Version: 1}, "id", "3:2:3:708:354:354")
	p.read(cmd{Op: "slip", ID: "r", Ref: "id"}, "id", "3:2:3:708:354:354:0:354")
	p.apply(cmd{Op: "reopen", ID: "r"})
	p.expect(cmd{Op: "slip", ID: "r", Ref: "id"}, "missing")
	p.apply(calc, cmd{Op: "void", ID: "r"})
	p.read(cmd{Op: "slip", ID: "r", Ref: "id"}, "id", "3:2:3:708:0:708:0:708")
}

func TestLeaveCapacityRestAndHourBounds(t *testing.T) {
	a := newRoster(t)
	a.apply(cmd{Op: "skill", ID: "sk", Ref: "w", Day: 50000, Kind: "k"},
		cmd{Op: "person", ID: "v", Ref: "o", Actor: "other", Amount: 1, Units: 1},
		cmd{Op: "skill", ID: "vsk", Ref: "v", Day: 2, Kind: "k"},
		cmd{Op: "request", ID: "l", Ref: "w", Day: 1, Units: 3},
		cmd{Op: "decide", ID: "l", Actor: "mgr", Kind: "grant"})
	a.expect(cmd{Op: "withdraw", ID: "l"}, "late")
	a.offer("first", "w", 4, 5)
	a.apply(cmd{Op: "publish", ID: "first", Actor: "mgr"})
	for _, tc := range []struct {
		id, worker string
		start      int
		code       string
	}{
		{"away", "w", 3, "absent"}, {"over", "w", 8, "overlap"}, {"close", "w", 18, "rest"},
		{"right", "w", 19, "ok"}, {"full", "v", 8, "capacity"}, {"free", "v", 9, "ok"},
		{"last", "w", 1000000, "ok"},
	} {
		a.offer(tc.id, tc.worker, tc.start, 1)
		a.expect(cmd{Op: "publish", ID: tc.id, Actor: "mgr"}, tc.code)
	}
	a.expect(cmd{Op: "shift", ID: "bad", Ref: "o", Day: 1000000, Units: 2, Kind: "k"}, "invalid")
	a.apply(cmd{Op: "cancel", ID: "free"}, cmd{Op: "limit", ID: "o", Amount: 2}, cmd{Op: "publish", ID: "full", Actor: "mgr"})
	a.expect(cmd{Op: "limit", ID: "o", Amount: 1}, "capacity")
	a.apply(cmd{Op: "cancel", ID: "full"}, cmd{Op: "limit", ID: "o", Amount: 1})
	a.check(cmd{Op: "load", ID: "o", Day: 9}, "ok", map[string]string{}, nil)
	a.check(cmd{Op: "load", ID: "o", Day: 10}, "ok", map[string]string{}, nil)
}

func TestWeekLimitProratesBothWays(t *testing.T) {
	a := newRoster(t)
	a.apply(cmd{Op: "skill", ID: "sk", Ref: "w", Day: 30, Kind: "k"})
	for i, id := range []string{"a", "b", "c", "d", "e"} {
		a.offer(id, "w", 1+22*i, 12)
		a.apply(cmd{Op: "publish", ID: id, Actor: "mgr"})
	}
	a.offer("extra", "w", 168, 2)
	a.expect(cmd{Op: "publish", ID: "extra", Actor: "mgr"}, "hours")
	a.apply(cmd{Op: "cancel", ID: "e"})
	a.offer("cross", "w", 163, 12)
	a.apply(cmd{Op: "publish", ID: "cross", Actor: "mgr"})
	for i, id := range []string{"f", "g", "h", "i"} {
		a.offer(id, "w", 185+22*i, 12)
		a.apply(cmd{Op: "publish", ID: id, Actor: "mgr"})
	}
	a.offer("over", "w", 273, 7)
	a.expect(cmd{Op: "publish", ID: "over", Actor: "mgr"}, "hours")
	a.offer("fits", "w", 273, 6)
	a.apply(cmd{Op: "publish", ID: "fits", Actor: "mgr"})
}
