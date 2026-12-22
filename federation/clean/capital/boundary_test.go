package capital_test

import (
	"bytes"
	"reflect"
	"testing"

	"network/wire"
)

type command = wire.Command
type rows = map[string]string

type history struct {
	t        *testing.T
	handle   wire.Handler
	snapshot []byte
}

type contact struct {
	service string
	request command
	result  wire.Result
}

func projection(service, op, id, value string) contact {
	return contact{service, command{Op: op, ID: id}, wire.Result{Code: "ok", Rows: rows{id: value}}}
}

func (h *history) step(c command, code string, view rows, calls ...contact) {
	h.t.Helper()
	before := bytes.Clone(h.snapshot)
	called := false
	next, r := h.handle(h.snapshot, c, func(service string, request command) wire.Result {
		if called || len(calls) != 1 || calls[0].service != service || calls[0].request != request {
			h.t.Fatalf("%+v unexpected peer request %s %+v, want %+v", c, service, request, calls)
		}
		called = true
		return calls[0].result
	})
	if called != (len(calls) == 1) {
		h.t.Fatalf("%+v missing peer contact", c)
	}
	if r.Code != code || !reflect.DeepEqual(r.Rows, view) {
		h.t.Fatalf("%+v returned %+v, want %s %#v", c, r, code, view)
	}
	if (view != nil || code != "ok") && !bytes.Equal(before, next) {
		h.t.Fatalf("%+v changed the snapshot", c)
	}
	h.snapshot = next
}

func (h *history) ok(c command, calls ...contact) {
	h.t.Helper()
	h.step(c, "ok", nil, calls...)
}

func (h *history) read(op, id, value string) {
	h.t.Helper()
	h.step(command{Op: op, ID: id}, "ok", rows{id: value})
}
