package finance_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"network/group/finance"
	"network/wire"
)

type history struct {
	t       *testing.T
	handler wire.Handler
	state   []byte
	call    wire.Call
}

func (h *history) step(c wire.Command, code string, rows map[string]string) {
	h.t.Helper()
	before := bytes.Clone(h.state)
	next, result := h.handler(h.state, c, h.call)
	if result.Code != code || !reflect.DeepEqual(result.Rows, rows) {
		h.t.Fatalf("%+v gave %+v, want %s %#v", c, result, code, rows)
	}
	if (code != "ok" || rows != nil) && !bytes.Equal(next, before) {
		h.t.Fatalf("%+v changed snapshot", c)
	}
	h.state = next
}

func (h *history) ok(commands ...wire.Command) {
	h.t.Helper()
	for _, c := range commands {
		h.step(c, "ok", nil)
	}
}

func (h *history) read(op, id, value string) {
	h.t.Helper()
	h.step(wire.Command{Op: op, ID: id}, "ok", map[string]string{id: value})
}

func registry(t *testing.T) *history {
	h := &history{t: t, handler: finance.Charter}
	h.ok(
		wire.Command{Op: "company", ID: "C", Actor: "owner", Kind: "USD"},
		wire.Command{Op: "branch", ID: "U", Ref: "C", Actor: "boss", Amount: 100},
		wire.Command{Op: "grant", ID: "G", Ref: "U", Key: "boss", Actor: "manager", Kind: "release", Amount: 100, Day: 9},
	)
	return h
}

func checkTerms(t *testing.T, payload []byte, id string, present bool) {
	t.Helper()
	var storage struct {
		Data struct{ Mandates map[string]map[string]any }
	}
	if err := json.Unmarshal(payload, &storage); err != nil {
		t.Fatal(err)
	}
	record := storage.Data.Mandates[id]
	if record == nil {
		t.Fatal("missing record", id)
	}
	for _, key := range []string{"Parent", "MaxCount", "Count"} {
		if _, ok := record[key]; ok != present {
			t.Fatalf("%s at %s, expected presence %t in %v", key, id, present, record)
		}
	}
}

func TestUpgradeAndChildReceipt(t *testing.T) {
	h := registry(t)
	sponsor := wire.Command{Op: "sponsor", ID: "D", Ref: "G", Key: "manager", Actor: "agent", Amount: 100, Day: 4, Units: 1}
	h.step(sponsor, "upgrade", nil)
	h.step(wire.Command{Op: "terms", ID: "unknown"}, "upgrade", nil)
	sign := wire.Command{Op: "sign", ID: "Q", Ref: "G", Site: "U", Actor: "manager", Key: "one", Kind: "release", Amount: 20}
	h.ok(sign, sign)
	sign.Key = "two"
	h.ok(sign)
	legacy := bytes.Clone(h.state)
	checkTerms(t, legacy, "G", false)
	h.read("permit", "G", "U:manager:release:100:9:active:40")
	h.ok(wire.Command{Op: "upgrade"})
	checkTerms(t, h.state, "G", true)
	h.read("permit", "G", "U:manager:release:100:9:active:40")
	h.read("terms", "G", "-:0:2:60")
	h.step(wire.Command{Op: "upgrade"}, "conflict", nil)
	h.ok(sponsor, wire.Command{Op: "grant", ID: "L", Ref: "U", Key: "boss", Actor: "other", Kind: "audit", Amount: 2, Day: 1})
	checkTerms(t, h.state, "L", true)
	child := wire.Command{Op: "sign", ID: "T", Ref: "D", Site: "U", Actor: "agent", Key: "one", Kind: "release", Amount: 61}
	h.step(child, "budget", nil)
	child.Amount = 60
	h.ok(child)
	another := child
	another.ID = "R"
	h.step(another, "quota", nil)
	h.ok(wire.Command{Op: "revoke", ID: "G", Actor: "owner"}, wire.Command{Op: "advance", Day: 10}, child)
	h.step(another, "conflict", nil)
	child.Amount = 59
	h.step(child, "disputed", nil)
	h.read("terms", "G", "-:0:3:0")
	h.read("terms", "D", "G:1:1:40")
	h.read("usage", "U", "2:100:3")
	h.step(wire.Command{Op: "audit", ID: "G"}, "ok", map[string]string{"one/Q": "G:20:1", "two/Q": "G:20:1", "one/T": "D:60:1"})
	h.step(wire.Command{Op: "receipt", ID: "T", Key: "one"}, "ok", map[string]string{"T": "D:U:agent:release:60:1"})
	h.state = legacy
	h.step(wire.Command{Op: "terms", ID: "G"}, "upgrade", nil)
	h.read("permit", "G", "U:manager:release:100:9:active:40")
}

func TestSeparationAndFaults(t *testing.T) {
	h := registry(t)
	h.ok(wire.Command{Op: "appoint", ID: "U", Actor: "manager"})
	sign := wire.Command{Op: "sign", ID: "Q", Ref: "G", Site: "U", Actor: "manager", Key: "one", Kind: "release", Amount: 1}
	h.step(sign, "separation", nil)
	h.ok(wire.Command{Op: "freeze", ID: "C"})
	h.step(sign, "conflict", nil)
	sign.Site = "other"
	h.step(sign, "denied", nil)
	h.state = bytes.Replace(h.state, []byte("manager"), []byte("outsider"), 1)
	h.step(wire.Command{Op: "upgrade"}, "corrupt", nil)
	h.handler = finance.Treasury
	h.step(wire.Command{Op: "balance"}, "corrupt", nil)
}
