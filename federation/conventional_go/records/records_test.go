package records_test

import (
	"bytes"
	"maps"
	"testing"

	"network/group/records"
	"network/wire"
)

type command = wire.Command

type history struct {
	t      *testing.T
	handle wire.Handler
	state  []byte
	peer   wire.Call
}

func (h *history) step(c command, code string, want map[string]string) {
	h.t.Helper()
	before := bytes.Clone(h.state)
	called := false
	next, reply := h.handle(h.state, c, func(service string, actual command) wire.Result {
		if h.peer == nil || called {
			h.t.Fatalf("unexpected call to %s %+v", service, actual)
		}
		called = true
		return h.peer(service, actual)
	})
	if (h.peer != nil) != called {
		h.t.Fatalf("missing peer call for %+v", c)
	}
	h.peer = nil
	if reply.Code != code || (want == nil) != (reply.Rows == nil) || !maps.Equal(want, reply.Rows) {
		h.t.Fatalf("%+v returned %+v, want %s %v", c, reply, code, want)
	}
	if (code != "ok" || want != nil) && !bytes.Equal(before, next) {
		h.t.Fatalf("snapshot changed on %+v", c)
	}
	h.state = next
}

func (h *history) expect(service string, c command, code, value string) {
	h.t.Helper()
	h.peer = func(to string, actual command) wire.Result {
		if service != to || actual != c {
			h.t.Fatalf("called %s %+v, want %s %+v", to, actual, service, c)
		}
		reply := wire.Result{Code: code}
		if value != "" {
			reply.Rows = map[string]string{c.ID: value}
		}
		return reply
	}
}

func (h *history) read(c command, value string) {
	h.t.Helper()
	h.step(c, "ok", map[string]string{c.ID: value})
}

func (h *history) ok(c command) {
	h.t.Helper()
	h.step(c, "ok", nil)
}

func (h *history) unit() {
	h.t.Helper()
	h.expect("charter", command{Op: "unit", ID: "U"}, "ok", "C:Boss:2000:active")
}

func TestCorruptionStopsBeforeContact(t *testing.T) {
	h := history{t: t, handle: records.Filing}
	h.unit()
	h.ok(command{Op: "enroll", ID: "S", Ref: "U", Actor: "O"})
	h.handle = records.Disclosure
	h.step(command{Op: "collection", ID: "V", Site: "U", Day: 1, Actor: "A"}, "corrupt", nil)
	h.handle = records.Filing
	h.state[len(h.state)-2] ^= 1
	h.step(command{Op: "enroll", ID: "T", Ref: "U", Actor: "O"}, "corrupt", nil)
}
