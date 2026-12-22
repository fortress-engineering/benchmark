package continuity_test

import (
	"bytes"
	"network/group/continuity"
	"network/wire"
	"reflect"
	"testing"
)

type command = wire.Command
type rows = map[string]string

type authority struct {
	t      *testing.T
	handle wire.Handler
	data   []byte
	peer   wire.Call
}

func (a *authority) check(c command, code string, want rows) {
	a.t.Helper()
	original := bytes.Clone(a.data)
	calls := 0
	data, r := a.handle(a.data, c, func(service string, request command) wire.Result {
		calls++
		if calls > 1 || a.peer == nil {
			a.t.Fatalf("unexpected peer request for %+v to %s %+v", c, service, request)
		}
		return a.peer(service, request)
	})
	if r.Code != code || !reflect.DeepEqual(r.Rows, want) {
		a.t.Fatalf("%+v got %#v, want %s %#v", c, r, code, want)
	}
	if code != "ok" || want != nil {
		if !bytes.Equal(data, original) || !bytes.Equal(a.data, original) {
			a.t.Fatalf("changed payload on read or rejection %+v", c)
		}
	} else if len(data) == 0 {
		a.t.Fatalf("missing committed payload for %+v", c)
	}
	a.data = bytes.Clone(data)
}

func (a *authority) ok(cs ...command) {
	a.t.Helper()
	for _, c := range cs {
		a.check(c, "ok", nil)
	}
}

func (a *authority) read(op, id, value string) {
	a.t.Helper()
	a.check(command{Op: op, ID: id}, "ok", rows{id: value})
}

func TestPayloadIntegrity(t *testing.T) {
	a := authority{t: t, handle: continuity.Outage}
	a.ok(command{Op: "advance", Day: 2})
	corrupt := bytes.Clone(a.data)
	corrupt[len(corrupt)-1] ^= 1
	for _, test := range []struct {
		name    string
		handler wire.Handler
		data    []byte
	}{
		{"truncated", continuity.Outage, a.data[:3]},
		{"modified", continuity.Outage, corrupt},
		{"wrong authority", continuity.Cover, a.data},
	} {
		t.Run(test.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted corrupt state")
				}
			}()
			test.handler(test.data, command{Op: "advance", Day: 3}, nil)
		})
	}
}
