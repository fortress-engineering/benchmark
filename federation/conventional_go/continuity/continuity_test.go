package continuity_test

import (
	"bytes"
	"reflect"
	"testing"

	"network/wire"
)

type cmd = wire.Command

type authority struct {
	t      *testing.T
	handle wire.Handler
	state  []byte
	peer   wire.Call
}

func (a *authority) check(c cmd, code string, rows map[string]string) {
	a.t.Helper()
	previous := bytes.Clone(a.state)
	contacted := false
	next, r := a.handle(a.state, c, func(service string, request cmd) wire.Result {
		if contacted || a.peer == nil {
			a.t.Fatalf("%+v unexpected call %s %+v", c, service, request)
		}
		contacted = true
		return a.peer(service, request)
	})
	if r.Code != code || !reflect.DeepEqual(r.Rows, rows) {
		a.t.Fatalf("%+v got %#v, want %s %#v", c, r, code, rows)
	}
	if !bytes.Equal(a.state, previous) {
		a.t.Fatal("handler modified input")
	}
	if code != "ok" || rows != nil {
		if !bytes.Equal(previous, next) {
			a.t.Fatalf("%+v changed snapshot", c)
		}
	} else if len(next) == 0 {
		a.t.Fatalf("%+v empty snapshot", c)
	}
	a.state = next
}

func (a *authority) ok(c cmd) {
	a.t.Helper()
	a.check(c, "ok", nil)
}
func (a *authority) reject(c cmd, code string) {
	a.t.Helper()
	a.check(c, code, nil)
}
func (a *authority) read(op, id, value string) {
	a.t.Helper()
	a.check(cmd{Op: op, ID: id}, "ok", map[string]string{id: value})
}

func peerRow(id, value string) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: value}}
}
