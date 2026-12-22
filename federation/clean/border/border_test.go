package border_test

import (
	"bytes"
	"reflect"
	"testing"

	"network/group/border"
	"network/wire"
)

type command = wire.Command

// Each step reconstructs its authority from bytes. The single expected
// peer interaction is checked independently of the reply it returns.
type history struct {
	t        *testing.T
	handle   wire.Handler
	previous []byte
}

func (h *history) step(c command, code string, rows map[string]string, service string, request command, result wire.Result) {
	h.t.Helper()
	before := bytes.Clone(h.previous)
	called := false
	next, got := h.handle(h.previous, c, func(name string, q command) wire.Result {
		if called || name != service || q != request {
			h.t.Fatalf("%v unexpected call %s %+v", c, name, q)
		}
		called = true
		return result
	})
	if called != (service != "") || got.Code != code || !reflect.DeepEqual(got.Rows, rows) {
		h.t.Fatalf("%+v got %+v called=%v want %s %#v service=%q", c, got, called, code, rows, service)
	}
	if (rows != nil || code != "ok") && !bytes.Equal(before, next) {
		h.t.Fatalf("unexpected change on %+v", c)
	}
	h.previous = next
}

func (h *history) run(c command, code string) {
	h.t.Helper()
	h.step(c, code, nil, "", command{}, wire.Result{})
}
func (h *history) read(c command, key, value string) {
	h.t.Helper()
	h.step(c, "ok", map[string]string{key: value}, "", command{}, wire.Result{})
}
func (h *history) peer(c command, service string, request command, value string) {
	h.t.Helper()
	h.step(c, "ok", nil, service, request, wire.Result{Code: "ok", Rows: map[string]string{request.ID: value}})
}
func (h *history) retry(c command, service string, request command, ack string) {
	h.t.Helper()
	for _, failure := range []string{"offline", "lost"} {
		h.step(c, "deferred", nil, service, request, wire.Result{Code: failure})
	}
	h.step(c, "ok", nil, service, request, wire.Result{Code: ack})
	h.run(c, "conflict")
}

func TestCustoms(t *testing.T) {
	h := history{t: t, handle: border.Customs}
	h.peer(command{Op: "importer", ID: "I", Ref: "U", Actor: "B"}, "charter", command{Op: "unit", ID: "U"}, "Co:Z:100:active")
	h.read(command{Op: "identity", ID: "I"}, "I", "U:Co:B:licensed")
	h.step(command{Op: "summary", ID: "I"}, "ok", map[string]string{}, "", command{}, wire.Result{})
	h.run(command{Op: "tariff", ID: "A", SKU: "J", Kind: "CN", Amount: 5000, Tax: 5000, Day: 1}, "ok")
	h.read(command{Op: "quote", ID: "Q", SKU: "J", Kind: "CN", Amount: 3}, "Q", "A:2:3:5")
	h.run(command{Op: "bond", ID: "X", Ref: "I", Amount: 5, Day: 1}, "ok")
	h.run(command{Op: "manifest", ID: "D", Ref: "I", Site: "S", Kind: "CN", Actor: "B"}, "ok")
	h.run(command{Op: "goods", ID: "G", Ref: "D", SKU: "J", Units: 6, Amount: 3}, "ok")
	h.run(command{Op: "goods", ID: "F", Ref: "D", SKU: "J", Units: 6, Amount: 3}, "ok")
	file := command{Op: "file", ID: "D", Key: "X"}
	h.run(file, "limit")
	h.run(command{Op: "remove", ID: "F"}, "ok")
	h.run(command{Op: "suspend", ID: "I"}, "ok")
	h.run(file, "conflict")
	h.run(command{Op: "license", ID: "I"}, "ok")
	h.run(file, "ok")
	h.run(command{Op: "ban", ID: "CN"}, "ok")
	h.run(command{Op: "advance", Day: 2}, "ok")
	h.read(command{Op: "coverage", ID: "X"}, "X", "I:5:1:5")
	h.run(command{Op: "inspect", ID: "D", Actor: "B", Kind: "wrong"}, "separation")
	h.run(command{Op: "inspect", ID: "D", Actor: "O", Kind: "hold", Amount: 6}, "ok")
	h.run(command{Op: "appeal", ID: "D", Actor: "B"}, "ok")
	h.run(command{Op: "decide", ID: "D", Actor: "V", Amount: 4}, "ok")
	remit := command{Op: "remit", ID: "P", Ref: "D", Key: "W", Amount: 9, Actor: "A"}
	query := command{Op: "wire", ID: "W"}
	h.step(remit, "waiting", nil, "treasury", query, wire.Result{Code: "ok", Rows: map[string]string{"W": "F:8:0:9:A:M:V:pending"}})
	h.peer(remit, "treasury", query, "F:9:0:9:A:M:V:final")
	h.retry(command{Op: "authorize", ID: "D", Key: "M", Actor: "V"}, "charter", command{Op: "sign", ID: "D", Actor: "V", Ref: "M", Key: "customs", Kind: "inspect", Amount: 1, Site: "U"}, "ok")
	h.read(command{Op: "coverage", ID: "X"}, "X", "I:5:1:0")
	for _, id := range []string{"L", "R"} {
		h.run(command{Op: "permit", ID: id, Ref: "G", Units: 3}, "ok")
		h.run(command{Op: "consign", ID: id}, "ok")
		h.run(command{Op: "finish", ID: "D"}, "incomplete")
		h.retry(command{Op: "unload", ID: id}, "warehouse", command{Op: "receive", ID: "B~" + id, Site: "S", SKU: "J", Units: 3}, "duplicate")
	}
	h.run(command{Op: "finish", ID: "D"}, "ok")
	h.read(command{Op: "item", ID: "G", Version: 1}, "G", "D:J:6:3:stocked:A:2:3")
	h.read(command{Op: "item", ID: "G"}, "G", "D:J:6:3:stocked:A:2:3:6:0")
	h.read(command{Op: "summary", ID: "I"}, "S", "2:3:4:9:0:6")
}

func TestTransit(t *testing.T) {
	h := history{t: t, handle: border.Transit}
	reg := command{Op: "register", ID: "A", Ref: "L", SKU: "J", Site: "S", Units: 3}
	h.peer(reg, "customs", command{Op: "delivery", ID: "L"}, "G:3:delivered")
	reg.ID = "B"
	h.run(reg, "duplicate")
	h.run(command{Op: "void", ID: "A"}, "ok")
	h.peer(reg, "customs", command{Op: "delivery", ID: "L"}, "G:3:delivered")
	h.peer(command{Op: "validate", ID: "B"}, "customs", command{Op: "item", ID: "G"}, "D:J:6:3:free:A:2:3:3:0")
	h.peer(command{Op: "admit", ID: "B"}, "customs", command{Op: "declaration", ID: "D"}, "I:S:CN:cleared:X:2:3:9:4")
	h.run(command{Op: "license", ID: "R", Kind: "DE", SKU: "J", Day: 1, Units: 3}, "ok")
	h.run(command{Op: "carrier", ID: "C", Actor: "Driver", Amount: 3}, "ok")
	for _, id := range []string{"X", "Y"} {
		h.run(command{Op: "book", ID: id, Ref: "B", Key: "R", Units: 3, Actor: "A"}, "ok")
		h.run(command{Op: "book", ID: "Z", Ref: "B", Key: "R", Units: 1, Actor: "A"}, "shortage")
		h.run(command{Op: "assign", ID: id, Ref: "C", Day: 1}, "ok")
		h.retry(command{Op: "approve", ID: id, Ref: "M", Site: "U", Actor: "V"}, "charter", command{Op: "sign", ID: id, Ref: "M", Site: "U", Actor: "V", Key: "transit", Kind: "ship", Amount: 3}, "ok")
		if id == "Y" {
			h.run(command{Op: "revoke", ID: "R"}, "ok")
			h.run(command{Op: "advance", Day: 4}, "ok")
		}
		h.retry(command{Op: "reserve", ID: id}, "warehouse", command{Op: "reserve", ID: "T~" + id, Site: "S", SKU: "J", Units: 3}, "duplicate")
		if id == "X" {
			h.run(command{Op: "recall", ID: id}, "ok")
			h.retry(command{Op: "release", ID: id}, "warehouse", command{Op: "cancel", ID: "T~X"}, "conflict")
		}
	}
	h.run(command{Op: "depart", ID: "Y"}, "ok")
	h.retry(command{Op: "dispatch", ID: "Y"}, "warehouse", command{Op: "dispatch", ID: "T~Y"}, "conflict")
	h.read(command{Op: "authority", ID: "R"}, "R", "DE:J:1:3:revoked:0:3")
	h.read(command{Op: "batch", ID: "B"}, "B", "L:G:J:S:3:available:D:I:CN:0:3")
	h.read(command{Op: "shipment", ID: "Y", Version: 1}, "Y", "B:R:3:A:C:1:enroute")
	h.read(command{Op: "loss", ID: "Y"}, "Y", "-:0:0:0:0")
	h.run(command{Op: "receive", ID: "Y", Actor: "Driver", Units: 4}, "separation")
	h.run(command{Op: "receive", ID: "Y", Actor: "Recipient", Units: 1}, "ok")
	h.run(command{Op: "survey", ID: "Y", Actor: "A", Amount: 100}, "ok")
	h.run(command{Op: "recover", ID: "Y", Units: 1}, "ok")
	h.run(command{Op: "settle", ID: "Y", Amount: 101}, "invalid")
	h.run(command{Op: "settle", ID: "Y", Amount: 90}, "ok")
	h.read(command{Op: "loss", ID: "Y"}, "Y", "Recipient:1:100:100:90")
	h.read(command{Op: "arrivals", ID: "C"}, "Y", "4:3:2:1")
}

func TestCorruptSnapshot(t *testing.T) {
	state, _ := border.Customs(nil, command{Op: "advance", Day: 2}, nil)
	state[len(state)-1] ^= 1
	defer func() {
		if recover() == nil {
			t.Fatal("damaged snapshot accepted")
		}
	}()
	border.Customs(state, command{Op: "advance", Day: 3}, nil)
}
