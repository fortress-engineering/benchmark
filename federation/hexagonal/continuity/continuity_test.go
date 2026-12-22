package continuity_test

import (
	"bytes"
	"network/wire"
	"reflect"
	"testing"
)

type cmd = wire.Command
type rows = map[string]string

type history struct {
	t      *testing.T
	handle wire.Handler
	data   []byte
}

type exchange struct {
	service string
	request cmd
	reply   wire.Result
}

func projection(service, op, id, value string) exchange {
	return exchange{service, cmd{Op: op, ID: id}, wire.Result{Code: "ok", Rows: rows{id: value}}}
}

func (h *history) check(c cmd, code string, want rows, contact ...exchange) {
	h.t.Helper()
	before := bytes.Clone(h.data)
	calls := 0
	next, result := h.handle(h.data, c, func(service string, request cmd) wire.Result {
		if calls >= len(contact) || service != contact[calls].service || request != contact[calls].request {
			h.t.Fatalf("%+v unexpected call %s %+v, want %+v", c, service, request, contact)
		}
		calls++
		return contact[calls-1].reply
	})
	if calls != len(contact) || calls > 1 || result.Code != code || !reflect.DeepEqual(result.Rows, want) {
		h.t.Fatalf("%+v got %+v and %d calls, want %s %#v and %d calls", c, result, calls, code, want, len(contact))
	}
	if !bytes.Equal(before, h.data) || ((code != "ok" || want != nil) && !bytes.Equal(next, before)) {
		h.t.Fatalf("%+v changed previous payload", c)
	}
	h.data = next
}

func (h *history) do(c cmd, contact ...exchange) {
	h.t.Helper()
	h.check(c, "ok", nil, contact...)
}

func (h *history) read(op, id, value string) {
	h.t.Helper()
	h.check(cmd{Op: op, ID: id}, "ok", rows{id: value})
}
