package border_test

import (
	"bytes"
	"reflect"
	"testing"

	"network/group/border"
	"network/wire"
)

type command = wire.Command

type history struct {
	t       *testing.T
	handle  wire.Handler
	payload []byte
}

func (h *history) check(c command, want wire.Result, peer wire.Call) {
	h.t.Helper()
	before := bytes.Clone(h.payload)
	called := false
	next, result := h.handle(h.payload, c, func(service string, request command) wire.Result {
		if called || peer == nil {
			h.t.Fatalf("unexpected call to %s %+v", service, request)
		}
		called = true
		return peer(service, request)
	})
	if !reflect.DeepEqual(result, want) || (peer != nil && !called) {
		h.t.Fatalf("%+v got %+v peer called %t, want %+v", c, result, called, want)
	}
	if want.Code != "ok" || want.Rows != nil {
		if !bytes.Equal(next, before) || !bytes.Equal(h.payload, before) {
			h.t.Fatalf("%s changed payload", c.Op)
		}
	}
	h.payload = next
}

func (h *history) write(commands ...command) {
	h.t.Helper()
	for _, c := range commands {
		h.check(c, wire.Result{Code: "ok"}, nil)
	}
}

func (h *history) reject(c command, code string) {
	h.t.Helper()
	h.check(c, wire.Result{Code: code}, nil)
}

func (h *history) read(c command, value string) {
	h.t.Helper()
	h.check(c, wire.Result{Code: "ok", Rows: map[string]string{c.ID: value}}, nil)
}

func (h *history) exchange(c command, service string, want command, reply wire.Result, code string) {
	h.t.Helper()
	h.check(c, wire.Result{Code: code}, func(to string, request command) wire.Result {
		if to != service || request != want {
			h.t.Fatalf("%s %+v, want %s %+v", to, request, service, want)
		}
		return reply
	})
}

func (h *history) retry(c command, service string, want command, replay string) {
	h.t.Helper()
	h.exchange(c, service, want, wire.Result{Code: "offline"}, "deferred")
	h.exchange(c, service, want, wire.Result{Code: "lost"}, "deferred")
	h.exchange(c, service, want, wire.Result{Code: replay}, "ok")
}

func TestCorruptSnapshotStopsBeforeContact(t *testing.T) {
	h := history{t: t, handle: border.Customs}
	h.write(command{Op: "advance", Day: 2})
	h.payload[len(h.payload)-1] ^= 1
	defer func() {
		if recover() == nil {
			t.Error("corrupt snapshot accepted")
		}
	}()
	border.Customs(h.payload, command{Op: "importer", ID: "I", Ref: "U", Actor: "A"}, func(string, command) wire.Result {
		t.Fatal("peer contacted with corrupt state")
		return wire.Result{}
	})
}
