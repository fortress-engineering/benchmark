package border_test

import (
	"bytes"
	"network/group/border"
	"network/wire"
	"reflect"
	"testing"
)

type command = wire.Command

type history struct {
	t      *testing.T
	handle wire.Handler
	state  []byte
}

func (h *history) expect(c command, call wire.Call, code string, rows map[string]string) {
	h.t.Helper()
	before := bytes.Clone(h.state)
	called := false
	next, result := h.handle(h.state, c, func(service string, peer command) wire.Result {
		if called || call == nil {
			h.t.Fatalf("%s unexpected peer request %s %+v", c.Op, service, peer)
		}
		called = true
		return call(service, peer)
	})
	if called != (call != nil) {
		h.t.Fatalf("%s missing peer request", c.Op)
	}
	if result.Code != code || !reflect.DeepEqual(result.Rows, rows) {
		h.t.Fatalf("%+v got %#v want %s %#v", c, result, code, rows)
	}
	if (rows != nil || code != "ok") && (!bytes.Equal(before, next) || !bytes.Equal(before, h.state)) {
		h.t.Fatalf("%s modified snapshot", c.Op)
	}
	h.state = bytes.Clone(next)
}

func (h *history) run(commands ...command) {
	h.t.Helper()
	for _, c := range commands {
		h.expect(c, nil, "ok", nil)
	}
}
func (h *history) reject(c command, reason string) {
	h.t.Helper()
	h.expect(c, nil, reason, nil)
}
func (h *history) read(c command, row string) {
	h.t.Helper()
	h.expect(c, nil, "ok", map[string]string{c.ID: row})
}

func (h *history) peer(c command, service string, request command, reply, row, want string) {
	h.t.Helper()
	h.expect(c, func(to string, got command) wire.Result {
		if to != service || got != request {
			h.t.Fatalf("got %s %+v want %s %+v", to, got, service, request)
		}
		result := wire.Result{Code: reply}
		if row != "" {
			result.Rows = map[string]string{got.ID: row}
		}
		return result
	}, want, nil)
}

func TestFailClosed(t *testing.T) {
	for _, handle := range []wire.Handler{border.Customs, border.Transit} {
		data, _ := handle(nil, command{Op: "advance", Day: 2}, nil)
		data[len(data)/2] ^= 1
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("corrupted state accepted")
				}
			}()
			handle(data, command{Op: "advance", Day: 3}, nil)
		}()
	}
}
