package workforce_test

import (
	"bytes"
	"reflect"
	"testing"

	"network/group/workforce"
	"network/wire"
)

type cmd = wire.Command
type service struct {
	t      *testing.T
	handle wire.Handler
	data   []byte
	peer   wire.Call
}

func (s *service) check(c cmd, code string, rows map[string]string) {
	s.t.Helper()
	before := bytes.Clone(s.data)
	called := false
	next, r := s.handle(s.data, c, func(service string, q cmd) wire.Result {
		if called || s.peer == nil {
			s.t.Fatalf("unexpected call to %s %+v", service, q)
		}
		called = true
		return s.peer(service, q)
	})
	if r.Code != code || !reflect.DeepEqual(r.Rows, rows) {
		s.t.Fatalf("%+v returned %+v, want %s %#v", c, r, code, rows)
	}
	if (code != "ok" || rows != nil) && !bytes.Equal(next, before) {
		s.t.Fatalf("%s changed state", c.Op)
	}
	s.data = next
}

func (s *service) apply(commands ...cmd) {
	s.t.Helper()
	for _, c := range commands {
		s.check(c, "ok", nil)
	}
}

func (s *service) read(c cmd, key, value string) {
	s.t.Helper()
	s.check(c, "ok", map[string]string{key: value})
}

func (s *service) expect(service string, q cmd, result wire.Result) {
	s.peer = func(name string, actual cmd) wire.Result {
		if name != service || actual != q {
			s.t.Fatalf("got %s %+v want %s %+v", name, actual, service, q)
		}
		s.peer = nil
		return result
	}
}

func newRoster(t *testing.T) *service {
	r := &service{t: t, handle: workforce.Roster}
	r.expect("charter", cmd{Op: "unit", ID: "U"}, wire.Result{Code: "ok", Rows: map[string]string{"U": "C:Manager:10:active"}})
	r.apply(cmd{Op: "office", ID: "O", Ref: "U", Actor: "Boss", Amount: 1},
		cmd{Op: "person", ID: "W", Ref: "O", Actor: "A", Amount: 101, Units: 1})
	return r
}

func TestFrozenAttendanceAndLostSignature(t *testing.T) {
	r := newRoster(t)
	r.apply(cmd{Op: "skill", ID: "S", Ref: "W", Kind: "Aid", Day: 7},
		cmd{Op: "holiday", ID: "O", Day: 8},
		cmd{Op: "shift", ID: "X", Ref: "O", Day: 166, Units: 6, Kind: "Aid"},
		cmd{Op: "offer", ID: "X", Ref: "W"})
	publish := cmd{Op: "publish", ID: "X", Actor: "Boss"}
	r.check(publish, "credential", nil)
	r.apply(cmd{Op: "skill", ID: "S2", Ref: "W", Kind: "Aid", Day: 8}, publish,
		cmd{Op: "revise", ID: "W", Units: 48, Amount: 500},
		cmd{Op: "holiday", ID: "O", Day: 7},
		cmd{Op: "advance", Day: 167},
		cmd{Op: "enter", ID: "X", Actor: "A"})
	r.read(cmd{Op: "time", ID: "X"}, "X", "167:0:0:0")
	r.check(cmd{Op: "exit", ID: "X", Actor: "A"}, "early", nil)
	r.apply(cmd{Op: "advance", Day: 173}, cmd{Op: "exit", ID: "X", Actor: "A"})
	r.read(cmd{Op: "time", ID: "X"}, "X", "167:172:5:3")
	approve := cmd{Op: "approve", ID: "X", Ref: "M", Actor: "Boss"}
	sign := cmd{Op: "sign", ID: "X", Ref: "M", Actor: "Boss", Site: "U", Key: "roster", Kind: "employ", Amount: 5}
	r.expect("charter", sign, wire.Result{Code: "lost"})
	r.check(approve, "deferred", nil)
	r.apply(cmd{Op: "amend", ID: "X", Actor: "A", Day: 167, Units: 4})
	sign.Amount = 4
	r.expect("charter", sign, wire.Result{Code: "disputed"})
	r.check(approve, "disputed", nil)
	r.apply(cmd{Op: "amend", ID: "X", Actor: "A", Day: 167, Units: 5})
	sign.Amount = 5
	r.expect("charter", sign, wire.Result{Code: "ok"})
	r.apply(approve)
	r.read(cmd{Op: "record", ID: "X", Version: 1}, "X", "W:O:U:C:A:167:172:101:1")
	r.read(cmd{Op: "record", ID: "X"}, "X", "W:O:U:C:A:167:172:101:1:00111")
	r.read(cmd{Op: "week", ID: "W", Day: 1}, "X", "2:0")
	r.read(cmd{Op: "week", ID: "W", Day: 2}, "X", "3:3")
	r.check(cmd{Op: "load", ID: "O", Day: 172}, "ok", map[string]string{})

	p := &service{t: t, handle: workforce.Payroll}
	p.peer = func(name string, q cmd) wire.Result {
		if name != "roster" {
			t.Fatalf("unexpected peer %s", name)
		}
		_, res := r.handle(r.data, q, nil)
		return res
	}
	p.apply(cmd{Op: "enroll", ID: "A", Ref: "W", Tax: 5000, Amount: 1},
		cmd{Op: "run", ID: "R", Ref: "C", Day: 2, Actor: "Maker"})
	p.read(cmd{Op: "verify", ID: "R", Ref: "A"}, "R", "0:1:0:0")
	p.apply(cmd{Op: "import", ID: "I", Ref: "R", Key: "X"})
	p.read(cmd{Op: "verify", ID: "R", Ref: "A"}, "R", "1:0:0:0")
	p.read(cmd{Op: "source", ID: "I"}, "I", "R:X:A:169:172:101:1:111:included")
	p.apply(cmd{Op: "calculate", ID: "R"}, cmd{Op: "change", ID: "A", Tax: 0})
	p.read(cmd{Op: "slip", ID: "R", Ref: "A", Version: 1}, "A", "3:2:3:708:354:354")
	p.apply(cmd{Op: "submit", ID: "R"})
	authorize := cmd{Op: "authorize", ID: "R", Ref: "N", Site: "U", Actor: "Boss"}
	request := cmd{Op: "sign", ID: "R", Ref: "N", Site: "U", Actor: "Boss", Key: "payroll", Kind: "release", Amount: 1}
	p.expect("charter", request, wire.Result{Code: "offline"})
	p.check(authorize, "deferred", nil)
	p.expect("charter", request, wire.Result{Code: "ok"})
	p.apply(authorize, cmd{Op: "release", ID: "P", Ref: "R", Key: "A", Amount: 300})
	p.check(cmd{Op: "release", ID: "Q", Ref: "R", Key: "A", Amount: 55}, "balance", nil)
	p.apply(cmd{Op: "release", ID: "Q", Ref: "R", Key: "A", Amount: 54})
	p.read(cmd{Op: "liability", ID: "C"}, "R", "2:354:354:354")
	p.check(cmd{Op: "close", ID: "R"}, "balance", nil)
	confirm := cmd{Op: "confirm", ID: "P", Ref: "T"}
	p.expect("treasury", cmd{Op: "wire", ID: "T"}, wire.Result{Code: "lost"})
	p.check(confirm, "deferred", nil)
	p.expect("treasury", cmd{Op: "wire", ID: "T"}, wire.Result{Code: "ok", Rows: map[string]string{"T": "F:300:2:5:X:Y:Z:final"}})
	p.apply(confirm)
	p.check(cmd{Op: "confirm", ID: "Q", Ref: "T"}, "duplicate", nil)
	p.read(cmd{Op: "slip", ID: "R", Ref: "A"}, "A", "3:2:3:708:354:354:300:54")
	p.expect("treasury", cmd{Op: "wire", ID: "T2"}, wire.Result{Code: "ok", Rows: map[string]string{"T2": "F:54:2:5:X:Y:Z:final"}})
	p.apply(cmd{Op: "confirm", ID: "Q", Ref: "T2"}, cmd{Op: "close", ID: "R"})
	p.read(cmd{Op: "liability", ID: "C"}, "R", "2:0:0:354")
}

func TestLeaveAndRestBoundaries(t *testing.T) {
	r := newRoster(t)
	r.apply(cmd{Op: "skill", ID: "S", Ref: "W", Kind: "Aid", Day: 1},
		cmd{Op: "request", ID: "L", Ref: "W", Day: 3, Units: 2},
		cmd{Op: "decide", ID: "L", Kind: "grant", Actor: "Boss"})
	for _, tc := range []struct {
		id    string
		start int
		code  string
	}{
		{"first", 1, "ok"}, {"during", 3, "absent"}, {"short", 12, "rest"}, {"next", 13, "ok"},
	} {
		r.apply(cmd{Op: "shift", ID: tc.id, Ref: "O", Kind: "Aid", Day: tc.start, Units: 2},
			cmd{Op: "offer", ID: tc.id, Ref: "W"})
		r.check(cmd{Op: "publish", ID: tc.id, Actor: "Boss"}, tc.code, nil)
	}
	r.apply(cmd{Op: "shift", ID: "last", Ref: "O", Kind: "Aid", Day: 1000000, Units: 1})
	r.check(cmd{Op: "shift", ID: "tooLong", Ref: "O", Kind: "Aid", Day: 1000000, Units: 2}, "invalid", nil)
}

func TestDamagedSnapshotFailsClosed(t *testing.T) {
	r := newRoster(t)
	r.data[len(r.data)-1] ^= 1
	defer func() {
		if recover() == nil {
			t.Fatal("accepted corrupt data")
		}
	}()
	r.handle(r.data, cmd{Op: "worker", ID: "W"}, nil)
}
