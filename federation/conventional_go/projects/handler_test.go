package projects_test

import (
	"bytes"
	"maps"
	"testing"

	"network/wire"
)

type history struct {
	t        *testing.T
	handler  wire.Handler
	previous []byte
}

func (h *history) run(c wire.Command, call wire.Call, want wire.Result) {
	h.t.Helper()
	before := bytes.Clone(h.previous)
	next, got := h.handler(h.previous, c, call)
	if got.Code != want.Code || (got.Rows == nil) != (want.Rows == nil) || !maps.Equal(got.Rows, want.Rows) {
		h.t.Fatalf("%+v returned %+v, want %+v", c, got, want)
	}
	if (want.Code != "ok" || want.Rows != nil) && !bytes.Equal(before, next) {
		h.t.Fatalf("%s changed payload on read or error", c.Op)
	}
	h.previous = next
}

func (h *history) peer(c wire.Command, service string, request wire.Command, reply wire.Result, want string) {
	h.t.Helper()
	calls := 0
	h.run(c, func(to string, got wire.Command) wire.Result {
		calls++
		if service != to || request != got {
			h.t.Fatalf("unexpected call %s %+v", to, got)
		}
		return reply
	}, wire.Result{Code: want})
	if calls != 1 {
		h.t.Fatalf("%s made %d calls", c.Op, calls)
	}
}

func (h *history) expect(c wire.Command, want string) {
	h.t.Helper()
	h.run(c, nil, wire.Result{Code: want})
}

func (h *history) ok(cmds ...wire.Command) {
	h.t.Helper()
	for _, c := range cmds {
		h.expect(c, "ok")
	}
}

func (h *history) read(c wire.Command, value string) {
	h.t.Helper()
	h.run(c, nil, projection(c.ID, value))
}

func projection(id, value string) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: value}}
}
