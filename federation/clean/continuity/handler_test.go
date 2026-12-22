package continuity_test

import (
	"bytes"
	"reflect"
	"testing"

	"network/group/continuity"
	"network/wire"
)

type command = wire.Command

type history struct {
	t       *testing.T
	handler wire.Handler
	call    wire.Call
	payload []byte
}

func (h *history) step(c command, code string, rows map[string]string) {
	h.t.Helper()
	before := bytes.Clone(h.payload)
	contacted := false
	next, got := h.handler(h.payload, c, func(name string, q command) wire.Result {
		if contacted || h.call == nil {
			h.t.Fatalf("unexpected call to %s with %+v", name, q)
		}
		contacted = true
		return h.call(name, q)
	})
	if got.Code != code || !reflect.DeepEqual(got.Rows, rows) {
		h.t.Fatalf("%+v gave %#v, want %s %#v", c, got, code, rows)
	}
	if (code != "ok" || rows != nil) && !reflect.DeepEqual(before, next) {
		h.t.Fatalf("%+v changed payload", c)
	}
	h.payload = next
}

func (h *history) ok(commands ...command) {
	h.t.Helper()
	for _, c := range commands {
		h.step(c, "ok", nil)
	}
}

func (h *history) read(op, id, row string) {
	h.t.Helper()
	h.step(command{Op: op, ID: id}, "ok", map[string]string{id: row})
}

func (h *history) reject(c command, code string) {
	h.t.Helper()
	h.step(c, code, nil)
}

func projection(id, row string) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: row}}
}

func TestCorruptionFailsBeforeContact(t *testing.T) {
	for _, handler := range []wire.Handler{continuity.Cover, continuity.Outage} {
		data, _ := handler(nil, command{Op: "advance", Day: 2}, nil)
		data[len(data)-2] ^= 1
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted damaged snapshot")
				}
			}()
			handler(data, command{Op: "advance", Day: 3}, nil)
		}()
	}
}
