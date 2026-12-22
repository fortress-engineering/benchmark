package workforce_test

import (
	"bytes"
	"reflect"
	"testing"

	"network/group/workforce"
	"network/wire"
)

type authority struct {
	handler wire.Handler
	data    []byte
	peer    wire.Call
}

func (a *authority) check(t *testing.T, c wire.Command, code string, rows map[string]string) {
	t.Helper()
	previous := bytes.Clone(a.data)
	called := false
	next, reply := a.handler(a.data, c, func(peer string, request wire.Command) wire.Result {
		if called || a.peer == nil {
			t.Fatalf("unexpected call %s %+v", peer, request)
		}
		called = true
		return a.peer(peer, request)
	})
	if reply.Code != code || !reflect.DeepEqual(reply.Rows, rows) {
		t.Fatalf("%+v: got %+v, want %s %v", c, reply, code, rows)
	}
	if (code != "ok" || rows != nil) && !bytes.Equal(previous, next) {
		t.Fatalf("%+v changed snapshot", c)
	}
	a.data = next
}

func (a *authority) commit(t *testing.T, commands ...wire.Command) {
	t.Helper()
	for _, c := range commands {
		a.check(t, c, "ok", nil)
	}
}

func TestAttendanceToRemittance(t *testing.T) {
	schedule := authority{handler: workforce.Roster}
	ledger := authority{handler: workforce.Payroll}
	schedule.peer = func(service string, c wire.Command) wire.Result {
		if service != "charter" || c != (wire.Command{Op: "unit", ID: "U"}) {
			t.Fatal(service, c)
		}
		return wire.Result{Code: "ok", Rows: map[string]string{"U": "Co:Head:1000:active"}}
	}
	schedule.commit(t,
		wire.Command{Op: "office", ID: "O", Ref: "U", Actor: "Boss", Amount: 2},
		wire.Command{Op: "person", ID: "W", Ref: "O", Actor: "P", Amount: 101, Units: 1},
		wire.Command{Op: "skill", ID: "C", Ref: "W", Kind: "Sort", Day: 7},
		wire.Command{Op: "holiday", ID: "O", Day: 8},
		wire.Command{Op: "shift", ID: "S", Ref: "O", Kind: "Sort", Day: 166, Units: 6},
		wire.Command{Op: "offer", ID: "S", Ref: "W"},
	)
	publish := wire.Command{Op: "publish", ID: "S", Actor: "Boss"}
	schedule.check(t, publish, "credential", nil)
	schedule.commit(t,
		wire.Command{Op: "skill", ID: "C2", Ref: "W", Kind: "Sort", Day: 8},
		publish,
		wire.Command{Op: "revise", ID: "W", Amount: 200, Units: 30},
		wire.Command{Op: "holiday", ID: "O", Day: 7},
		wire.Command{Op: "advance", Day: 167},
		wire.Command{Op: "enter", ID: "S", Actor: "P"},
	)
	schedule.check(t, wire.Command{Op: "time", ID: "S"}, "ok", map[string]string{"S": "167:0:0:0"})
	schedule.commit(t, wire.Command{Op: "suspend", ID: "W"}, wire.Command{Op: "advance", Day: 200}, wire.Command{Op: "exit", ID: "S", Actor: "P"})
	schedule.check(t, wire.Command{Op: "time", ID: "S"}, "ok", map[string]string{"S": "167:172:5:3"})
	schedule.check(t, wire.Command{Op: "duty", ID: "S", Version: 1}, "ok", map[string]string{"S": "O:Sort:166:172:W:filed"})

	// Charter remembers the first attempt even though its reply was lost.
	expected := wire.Command{Op: "sign", ID: "S", Site: "U", Ref: "M", Key: "roster", Kind: "employ", Actor: "Boss", Amount: 5}
	var signature wire.Command
	schedule.peer = func(service string, c wire.Command) wire.Result {
		if service != "charter" {
			t.Fatal(service)
		}
		if signature.Op == "" {
			if c != expected {
				t.Fatalf("signature %+v", c)
			}
			signature = c
			return wire.Result{Code: "lost"}
		}
		if signature != c {
			return wire.Result{Code: "disputed"}
		}
		return wire.Result{Code: "ok"}
	}
	approve := wire.Command{Op: "approve", ID: "S", Actor: "Boss", Ref: "M"}
	schedule.check(t, approve, "deferred", nil)
	amend := wire.Command{Op: "amend", ID: "S", Actor: "P", Day: 167, Units: 4}
	schedule.commit(t, amend)
	schedule.check(t, approve, "disputed", nil)
	amend.Units = 5
	schedule.commit(t, amend, approve)
	schedule.check(t, wire.Command{Op: "record", ID: "S", Version: 1}, "ok", map[string]string{"S": "W:O:U:Co:P:167:172:101:1"})
	schedule.check(t, wire.Command{Op: "record", ID: "S"}, "ok", map[string]string{"S": "W:O:U:Co:P:167:172:101:1:00111"})
	schedule.check(t, wire.Command{Op: "week", ID: "W", Day: 1}, "ok", map[string]string{"S": "2:0"})

	ledger.peer = func(service string, c wire.Command) wire.Result {
		if service != "roster" {
			t.Fatal(service)
		}
		next, reply := workforce.Roster(schedule.data, c, nil)
		if !bytes.Equal(next, schedule.data) {
			t.Fatal("peer read changed roster")
		}
		return reply
	}
	ledger.commit(t, wire.Command{Op: "enroll", ID: "P", Ref: "W", Tax: 5000, Amount: 1}, wire.Command{Op: "run", ID: "R", Ref: "Co", Day: 2, Actor: "Maker"})
	verify := wire.Command{Op: "verify", ID: "R", Ref: "P"}
	ledger.check(t, verify, "ok", map[string]string{"R": "0:1:0:0"})
	ledger.commit(t, wire.Command{Op: "import", ID: "I", Ref: "R", Key: "S"})
	ledger.check(t, verify, "ok", map[string]string{"R": "1:0:0:0"})
	ledger.check(t, wire.Command{Op: "source", ID: "I"}, "ok", map[string]string{"I": "R:S:P:169:172:101:1:111:included"})
	ledger.commit(t, wire.Command{Op: "calculate", ID: "R"}, wire.Command{Op: "change", ID: "P"}, wire.Command{Op: "submit", ID: "R"})
	ledger.check(t, wire.Command{Op: "slip", ID: "R", Ref: "P", Version: 1}, "ok", map[string]string{"P": "3:2:3:708:354:354"})

	fault := "offline"
	ledger.peer = func(service string, c wire.Command) wire.Result {
		if service != "charter" || c != (wire.Command{Op: "sign", ID: "R", Ref: "Release", Site: "U", Actor: "A", Key: "payroll", Kind: "release", Amount: 1}) {
			t.Fatal(service, c)
		}
		return wire.Result{Code: fault}
	}
	authorize := wire.Command{Op: "authorize", ID: "R", Ref: "Release", Site: "U", Actor: "A"}
	ledger.check(t, authorize, "deferred", nil)
	fault = "ok"
	ledger.commit(t, authorize, wire.Command{Op: "release", ID: "A", Ref: "R", Key: "P", Amount: 200})
	second := wire.Command{Op: "release", ID: "B", Ref: "R", Key: "P", Amount: 155}
	ledger.check(t, second, "balance", nil)
	second.Amount = 154
	ledger.commit(t, second)
	ledger.check(t, wire.Command{Op: "liability", ID: "Co"}, "ok", map[string]string{"R": "2:354:354:354"})
	ledger.check(t, wire.Command{Op: "close", ID: "R"}, "balance", nil)
	fault = "lost"
	ledger.peer = func(service string, c wire.Command) wire.Result {
		if service != "treasury" || c.Op != "wire" {
			t.Fatal(service, c)
		}
		return wire.Result{Code: fault, Rows: map[string]string{"X": "F:200:1:20:M:G:T:final", "Y": "F:154:1:20:M:G:T:final"}}
	}
	confirm := wire.Command{Op: "confirm", ID: "A", Ref: "X"}
	ledger.check(t, confirm, "deferred", nil)
	fault = "ok"
	ledger.commit(t, confirm)
	ledger.check(t, wire.Command{Op: "confirm", ID: "B", Ref: "X"}, "duplicate", nil)
	ledger.commit(t, wire.Command{Op: "confirm", ID: "B", Ref: "Y"}, wire.Command{Op: "close", ID: "R"})
	ledger.check(t, wire.Command{Op: "liability", ID: "Co"}, "ok", map[string]string{"R": "2:0:0:354"})
	ledger.check(t, wire.Command{Op: "slip", ID: "R", Ref: "P"}, "ok", map[string]string{"P": "3:2:3:708:354:354:354:0"})
}

func TestCorruptSnapshot(t *testing.T) {
	data, _ := workforce.Payroll(nil, wire.Command{Op: "run", ID: "R", Ref: "Co", Day: 1, Actor: "P"}, nil)
	data[len(data)-1] ^= 1
	defer func() {
		if recover() == nil {
			t.Fatal("accepted corrupt snapshot")
		}
	}()
	workforce.Payroll(data, wire.Command{Op: "summary", ID: "R"}, nil)
}
