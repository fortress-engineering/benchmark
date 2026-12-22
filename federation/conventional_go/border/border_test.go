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
	t        *testing.T
	handle   wire.Handler
	snapshot []byte
}

func (h *history) run(c command, want wire.Result, call wire.Call) {
	h.t.Helper()
	previous := bytes.Clone(h.snapshot)
	if call == nil {
		call = func(service string, request command) wire.Result {
			h.t.Fatalf("%+v made unexpected call to %s %+v", c, service, request)
			return wire.Result{}
		}
	}
	next, r := h.handle(h.snapshot, c, call)
	if !reflect.DeepEqual(r, want) {
		h.t.Fatalf("%+v got %#v, want %#v", c, r, want)
	}
	if (r.Code != "ok" || r.Rows != nil) && !reflect.DeepEqual(next, previous) {
		h.t.Fatalf("%+v changed state", c)
	}
	h.snapshot = next
}

func (h *history) expect(c command, code string) {
	h.t.Helper()
	h.run(c, wire.Result{Code: code}, nil)
}

func (h *history) ok(commands ...command) {
	h.t.Helper()
	for _, c := range commands {
		h.expect(c, "ok")
	}
}

func (h *history) read(c command, value string) {
	h.t.Helper()
	h.run(c, wire.Result{Code: "ok", Rows: map[string]string{c.ID: value}}, nil)
}

func (h *history) contact(c command, service string, request command, reply wire.Result, code string) {
	h.t.Helper()
	calls := 0
	h.run(c, wire.Result{Code: code}, func(to string, got command) wire.Result {
		calls++
		if to != service || request != got {
			h.t.Fatalf("got %s %+v, want %s %+v", to, got, service, request)
		}
		return reply
	})
	if calls != 1 {
		h.t.Fatalf("%s made %d calls", c.Op, calls)
	}
}

func (h *history) retry(c command, service string, request command, retryCode string) {
	h.t.Helper()
	h.contact(c, service, request, wire.Result{Code: "offline"}, "deferred")
	h.contact(c, service, request, wire.Result{Code: "lost"}, "deferred")
	h.contact(c, service, request, wire.Result{Code: retryCode}, "ok")
}

func manifest(t *testing.T) *history {
	h := &history{t: t, handle: border.Customs}
	h.contact(command{Op: "importer", ID: "I", Actor: "broker", Ref: "U"}, "charter", command{Op: "unit", ID: "U"},
		wire.Result{Code: "ok", Rows: map[string]string{"U": "company:boss:100:active"}}, "ok")
	h.run(command{Op: "summary", ID: "I"}, wire.Result{Code: "ok", Rows: map[string]string{}}, nil)
	h.ok(
		command{Op: "tariff", ID: "old", SKU: "S", Kind: "GB", Amount: 5000, Tax: 2500, Day: 1},
		command{Op: "tariff", ID: "new", SKU: "S", Kind: "GB", Day: 2},
		command{Op: "bond", ID: "B", Ref: "I", Amount: 91, Day: 1},
		command{Op: "manifest", ID: "D", Ref: "I", Actor: "broker", Site: "W", Kind: "GB"},
		command{Op: "goods", ID: "G", Ref: "D", SKU: "S", Units: 8, Amount: 101},
		command{Op: "goods", ID: "X", Ref: "D", SKU: "unknown", Units: 1, Amount: 1},
	)
	return h
}

func TestFilingIsAtomicAndFrozen(t *testing.T) {
	h := manifest(t)
	h.expect(command{Op: "advance", Day: 0}, "stale")
	h.expect(command{Op: "advance", Day: 365001}, "invalid")
	h.expect(command{Op: "tariff", ID: "other", SKU: "S", Kind: "GB", Day: 1}, "duplicate")
	h.read(command{Op: "quote", ID: "Q", SKU: "S", Kind: "GB", Amount: 101}, "old:51:38:89")
	file := command{Op: "file", ID: "D", Key: "B"}
	h.expect(file, "missing")
	h.read(command{Op: "item", ID: "G"}, "D:S:8:101:listed:-:0:0:0:0")
	h.ok(command{Op: "remove", ID: "X"}, command{Op: "ban", ID: "GB"})
	h.expect(file, "embargo")
	h.ok(command{Op: "lift", ID: "GB"}, command{Op: "suspend", ID: "I"})
	h.expect(command{Op: "file", ID: "D", Key: "absent"}, "conflict")
	h.ok(command{Op: "license", ID: "I"}, command{Op: "bond", ID: "tiny", Ref: "I", Amount: 88, Day: 1})
	h.expect(command{Op: "file", ID: "D", Key: "tiny"}, "limit")
	h.ok(file, command{Op: "advance", Day: 2})
	h.read(command{Op: "coverage", ID: "B"}, "I:91:1:89")
	h.read(command{Op: "quote", ID: "Q", SKU: "S", Kind: "GB", Amount: 101}, "new:0:0:0")
	h.ok(command{Op: "withdraw", ID: "D"})
	h.read(command{Op: "item", ID: "G", Version: 1}, "D:S:8:101:cancelled:old:51:38")
	h.read(command{Op: "coverage", ID: "B"}, "I:91:1:0")
	h.run(command{Op: "summary", ID: "I"}, wire.Result{Code: "ok", Rows: map[string]string{}}, nil)
}

func TestPaidReleaseAndTransitIntake(t *testing.T) {
	h := manifest(t)
	h.ok(command{Op: "remove", ID: "X"}, command{Op: "file", ID: "D", Key: "B"}, command{Op: "ban", ID: "GB"})
	h.expect(command{Op: "inspect", ID: "D", Actor: "broker", Kind: "hold"}, "separation")
	h.ok(command{Op: "inspect", ID: "D", Actor: "inspector", Kind: "hold", Amount: 21},
		command{Op: "appeal", ID: "D", Actor: "broker"},
		command{Op: "decide", ID: "D", Actor: "judge", Amount: 11})
	authorize := command{Op: "authorize", ID: "D", Actor: "signer", Key: "M"}
	h.expect(authorize, "balance")
	remit := command{Op: "remit", ID: "P", Ref: "D", Key: "wire", Amount: 100, Actor: "payer"}
	for _, tc := range []struct{ value, code string }{
		{"F:99:1:2:payer:M:A:pending", "waiting"},
		{"F:100:1:2:other:M:A:final", "mismatch"},
		{"F:100:1:2:payer:M:A:final", "ok"},
	} {
		h.contact(remit, "treasury", command{Op: "wire", ID: "wire"}, wire.Result{Code: "ok", Rows: map[string]string{"wire": tc.value}}, tc.code)
	}
	h.read(command{Op: "payment", ID: "P"}, "D:wire:100:payer")
	h.retry(authorize, "charter", command{Op: "sign", ID: "D", Ref: "M", Site: "U", Actor: "signer", Key: "customs", Kind: "inspect", Amount: 1}, "ok")
	h.ok(command{Op: "permit", ID: "part", Ref: "G", Units: 5}, command{Op: "permit", ID: "unused", Ref: "G", Units: 3})
	h.expect(command{Op: "permit", ID: "extra", Ref: "G", Units: 1}, "shortage")
	h.ok(command{Op: "retract", ID: "unused"}, command{Op: "consign", ID: "part"})
	h.retry(command{Op: "unload", ID: "part"}, "warehouse", command{Op: "receive", ID: "B~part", Site: "W", SKU: "S", Units: 5}, "duplicate")
	h.expect(command{Op: "finish", ID: "D"}, "incomplete")
	h.run(command{Op: "summary", ID: "I"}, wire.Result{Code: "ok", Rows: map[string]string{"W": "51:38:11:100:0:5"}}, nil)

	tr := &history{t: t, handle: border.Transit}
	customs := func(service string, c command) wire.Result {
		if service != "customs" {
			t.Fatal(service)
		}
		next, r := border.Customs(h.snapshot, c, nil)
		if !bytes.Equal(next, h.snapshot) {
			t.Fatal("customs read wrote data")
		}
		return r
	}
	for _, c := range []command{
		{Op: "register", ID: "batch", Ref: "part", SKU: "S", Site: "W", Units: 5},
		{Op: "validate", ID: "batch"}, {Op: "admit", ID: "batch"},
	} {
		tr.run(c, wire.Result{Code: "ok"}, customs)
	}
	tr.read(command{Op: "batch", ID: "batch"}, "part:G:S:W:5:available:D:I:GB:0:0")
	h.ok(command{Op: "permit", ID: "rest", Ref: "G", Units: 3}, command{Op: "consign", ID: "rest"})
	h.contact(command{Op: "unload", ID: "rest"}, "warehouse", command{Op: "receive", ID: "B~rest", Site: "W", SKU: "S", Units: 3}, wire.Result{Code: "ok"}, "ok")
	h.ok(command{Op: "finish", ID: "D"})
	h.read(command{Op: "item", ID: "G"}, "D:S:8:101:stocked:old:51:38:8:0")
}
