package finance

import (
	"bytes"
	"reflect"
	"testing"

	"network/wire"
)

type authority struct {
	t        *testing.T
	handle   wire.Handler
	snapshot []byte
	call     wire.Call
}

func (a *authority) check(c wire.Command, code string, rows map[string]string) {
	a.t.Helper()
	prior := bytes.Clone(a.snapshot)
	next, reply := a.handle(a.snapshot, c, a.call)
	if reply.Code != code || !reflect.DeepEqual(rows, reply.Rows) {
		a.t.Fatalf("%+v returned %#v, want %s %#v", c, reply, code, rows)
	}
	if (rows != nil || code != "ok") && !bytes.Equal(prior, next) {
		a.t.Fatalf("%+v rewrote snapshot", c)
	}
	a.snapshot = next
}

func (a *authority) commit(commands ...wire.Command) {
	a.t.Helper()
	for _, c := range commands {
		a.check(c, "ok", nil)
	}
}

func (a *authority) read(op, id, want string) {
	a.t.Helper()
	a.check(wire.Command{Op: op, ID: id}, "ok", map[string]string{id: want})
}

func newRegistry(t *testing.T) *authority {
	a := &authority{t: t, handle: Charter}
	a.commit(
		wire.Command{Op: "company", ID: "A", Actor: "o", Kind: "EUR"},
		wire.Command{Op: "branch", ID: "x", Ref: "A", Actor: "s", Amount: 100},
		wire.Command{Op: "grant", ID: "root", Ref: "x", Key: "s", Actor: "p", Amount: 150, Day: 8, Kind: "release"},
	)
	return a
}

func TestUpgradeAndChildCharges(t *testing.T) {
	a := newRegistry(t)
	sponsor := wire.Command{Op: "sponsor", ID: "sub", Ref: "root", Key: "p", Actor: "q", Amount: 120, Day: 6, Units: 1}
	a.check(sponsor, "upgrade", nil)
	a.check(wire.Command{Op: "terms", ID: "missing"}, "upgrade", nil)
	first := wire.Command{Op: "sign", ID: "1", Ref: "root", Site: "x", Key: "treasury", Kind: "release", Actor: "p", Amount: 60}
	a.commit(first, first)
	if bytes.Contains(a.snapshot, []byte(`"Terms"`)) {
		t.Fatal("legacy record contains terms")
	}
	a.read("permit", "root", "x:p:release:150:8:active:60")
	a.commit(wire.Command{Op: "upgrade"})
	if !bytes.Contains(a.snapshot, []byte(`"Terms":{"Parent":"","MaxCount":0,"Count":1}`)) {
		t.Fatal("did not persist reconstructed terms")
	}
	a.read("permit", "root", "x:p:release:150:8:active:60")
	a.read("terms", "root", "-:0:1:90")
	a.commit(sponsor, wire.Command{Op: "advance", Day: 6})
	child := wire.Command{Op: "sign", ID: "2", Ref: "sub", Site: "x", Key: "treasury", Kind: "release", Actor: "q", Amount: 91}
	a.check(child, "budget", nil)
	child.Amount = 90
	a.commit(child)
	again := child
	again.ID = "3"
	a.check(again, "quota", nil)
	a.read("terms", "root", "-:0:2:0")
	a.read("terms", "sub", "root:1:1:30")
	a.read("usage", "x", "2:150:2")
	a.check(wire.Command{Op: "audit", ID: "root"}, "ok", map[string]string{"treasury/1": "root:60:1", "treasury/2": "sub:90:6"})
	a.commit(wire.Command{Op: "revoke", ID: "root", Actor: "o"}, wire.Command{Op: "advance", Day: 9}, child)
	a.check(again, "conflict", nil)
	child.Amount = 1
	a.check(child, "disputed", nil)
	a.read("permit", "sub", "x:q:release:120:6:active:90")
}

func TestCurrentSupervisorAndFrozenCompany(t *testing.T) {
	a := newRegistry(t)
	sign := wire.Command{Op: "sign", ID: "1", Ref: "root", Site: "x", Key: "treasury", Kind: "release", Actor: "p", Amount: 100}
	a.commit(wire.Command{Op: "appoint", ID: "x", Actor: "p"})
	a.check(sign, "separation", nil)
	a.commit(wire.Command{Op: "appoint", ID: "x", Actor: "s"}, wire.Command{Op: "freeze", ID: "A"}, wire.Command{Op: "cap", ID: "x", Amount: 99})
	a.check(sign, "conflict", nil)
	a.commit(wire.Command{Op: "thaw", ID: "A"})
	a.check(sign, "ceiling", nil)
	sign.Amount = 75
	a.commit(sign)
	sign.Key = "other"
	a.commit(sign)
	a.read("usage", "x", "1:150:2")
}

func TestNewRootAfterUpgradeAndSnapshotValidation(t *testing.T) {
	a := newRegistry(t)
	legacy := a.snapshot
	a.commit(wire.Command{Op: "upgrade"}, wire.Command{Op: "grant", ID: "new", Ref: "x", Key: "s", Actor: "q", Amount: 10, Day: 1, Kind: "inspect"})
	a.read("terms", "new", "-:0:0:10")
	a.check(wire.Command{Op: "upgrade"}, "conflict", nil)
	bad := bytes.Replace(legacy, []byte(`"Generation":1`), []byte(`"Generation":2`), 1)
	defer func() {
		if recover() == nil {
			t.Fatal("accepted an upgrade with no converted records")
		}
	}()
	Charter(bad, wire.Command{Op: "generation"}, nil)
}
