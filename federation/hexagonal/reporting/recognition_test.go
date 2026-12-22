package reporting

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"network/wire"
)

// Each step starts from only the prior payload. A nil exchange forbids
// peer contact, including implicit retries on ambiguous outcomes.
type history struct {
	t       *testing.T
	handler wire.Handler
	payload []byte
}

type exchange struct {
	service string
	request wire.Command
	reply   wire.Result
}

func (h *history) step(cmd wire.Command, code string, want rows, peer *exchange) {
	h.t.Helper()
	before := bytes.Clone(h.payload)
	called := false
	next, got := h.handler(h.payload, cmd, func(service string, c wire.Command) wire.Result {
		if called || peer == nil || service != peer.service || c != peer.request {
			h.t.Fatalf("%s made unexpected call %s %+v", cmd.Op, service, c)
		}
		called = true
		return peer.reply
	})
	if called != (peer != nil) || got.Code != code || !reflect.DeepEqual(rows(got.Rows), want) {
		h.t.Fatalf("%+v got %+v (contact %v), want %s %#v", cmd, got, called, code, want)
	}
	if (code != "ok" || want != nil) && (!bytes.Equal(before, next) || !bytes.Equal(before, h.payload)) {
		h.t.Fatalf("%s changed state on read or rejection", cmd.Op)
	}
	h.payload = next
}

func (h *history) apply(commands ...wire.Command) {
	h.t.Helper()
	for _, cmd := range commands {
		h.step(cmd, "ok", nil, nil)
	}
}

func observe(service, op, id, value string) *exchange {
	return &exchange{service, wire.Command{Op: op, ID: id}, wire.Result{Code: "ok", Rows: map[string]string{id: value}}}
}

func TestRecognitionMigrationAndAmbiguousSignature(t *testing.T) {
	h := history{t: t, handler: Recognition}
	h.step(wire.Command{Op: "roll", ID: "C"}, "upgrade", nil, nil)
	h.step(wire.Command{Op: "book", ID: "B", Ref: "U", Actor: "K"}, "ok", nil, observe("charter", "unit", "U", "Firm:Boss:100:active"))
	h.step(wire.Command{Op: "acquire", ID: "A", Ref: "B", Key: "S", Kind: "trade", Actor: "M"}, "ok", nil,
		observe("sales", "receivable", "S", "Sale:Buyer:10:7:3:1:2:4:open"))
	h.apply(
		wire.Command{Op: "split", ID: "b", Ref: "A", Amount: 2, Day: 1, Units: 2, Kind: "straight"},
		wire.Command{Op: "split", ID: "Z", Ref: "A", Amount: 2, Day: 1, Units: 1, Kind: "point"},
		wire.Command{Op: "submit", ID: "A"},
	)
	legacy := wire.Command{Op: "line", ID: "Z", Version: 1}
	h.step(legacy, "ok", rows{"Z": "A:2:1:1:point:awaiting:4"}, nil)
	auth := wire.Command{Op: "authorize", ID: "A", Key: "W", Actor: "K"}
	sign := &exchange{"charter", wire.Command{Op: "sign", ID: "A", Ref: "W", Actor: "K", Site: "U", Key: "recognition", Kind: "report", Amount: 7}, wire.Result{Code: "lost"}}
	h.step(auth, "deferred", nil, sign)
	h.step(wire.Command{Op: "return", ID: "A"}, "signed", nil,
		&exchange{"charter", wire.Command{Op: "receipt", ID: "A", Key: "recognition"}, wire.Result{Code: "ok", Rows: map[string]string{"A": "W:U:K:report:7:1"}}})
	sign.reply.Code = "ok"
	h.step(auth, "ok", nil, sign)
	h.apply(wire.Command{Op: "deliver", ID: "Z", Day: 1}, wire.Command{Op: "cut", ID: "C", Day: 1},
		wire.Command{Op: "calculate", ID: "E", Ref: "C", Key: "Z"})
	h.step(wire.Command{Op: "seal", ID: "C"}, "incomplete", nil, nil)
	original := bytes.Clone(h.payload)
	h.apply(wire.Command{Op: "migrate"})
	var old struct{ Prices map[string]int64 }
	var upgraded struct {
		Prices    map[string]revisedPrice
		Originals map[string]int64
	}
	if json.Unmarshal(original, &old) != nil || old.Prices["A"] != 7 || json.Unmarshal(h.payload, &upgraded) != nil ||
		upgraded.Originals["A"] != 7 || upgraded.Prices["A"] != (revisedPrice{7, 1}) {
		t.Fatalf("wrong physical price migration %s -> %s", original, h.payload)
	}
	h.step(legacy, "ok", rows{"Z": "A:2:1:1:point:delivered:4"}, nil)
	h.apply(wire.Command{Op: "calculate", ID: "F", Ref: "C", Key: "b"},
		wire.Command{Op: "propose", ID: "P", Ref: "A", Actor: "M", Amount: 2},
		wire.Command{Op: "propose", ID: "Q", Ref: "A", Actor: "M", Amount: 3})
	h.step(wire.Command{Op: "apply", ID: "P", Actor: "Wrong"}, "pending", nil, nil)
	h.apply(wire.Command{Op: "seal", ID: "C"}, wire.Command{Op: "apply", ID: "P", Actor: "K"})
	h.step(wire.Command{Op: "apply", ID: "Q", Actor: "K"}, "stale", nil, nil)
	h.step(wire.Command{Op: "position", ID: "A"}, "ok", rows{"A": "2:5:-3"}, nil)
	h.step(wire.Command{Op: "revision", ID: "A"}, "ok", rows{"A": "2:2:7"}, nil)
	h.apply(wire.Command{Op: "advance", Day: 2}, wire.Command{Op: "cut", ID: "D", Day: 2},
		wire.Command{Op: "calculate", ID: "G", Ref: "D", Key: "Z"},
		wire.Command{Op: "calculate", ID: "H", Ref: "D", Key: "b"},
		wire.Command{Op: "seal", ID: "D"})
	h.step(wire.Command{Op: "roll", ID: "D"}, "ok", rows{"G": "B:A:Z:-3", "H": "B:A:b:0"}, nil)
	h.step(wire.Command{Op: "roll", ID: "C"}, "ok", rows{"E": "B:A:Z:4", "F": "B:A:b:1"}, nil)
	h.step(wire.Command{Op: "position", ID: "A"}, "ok", rows{"A": "2:2:0"}, nil)
	h.step(wire.Command{Op: "acquire", ID: "New", Ref: "B", Key: "S", Kind: "term", Actor: "M"}, "ok", nil,
		observe("subscription", "invoice", "S", "N:2:1:2:3:44:8:0:0:44:open"))
	h.step(wire.Command{Op: "revision", ID: "New"}, "ok", rows{"New": "1:44:44"}, nil)
}

func TestMissingReceiptAndValuation(t *testing.T) {
	h := history{t: t, handler: Recognition}
	h.step(wire.Command{Op: "book", ID: "B", Ref: "U", Actor: "K"}, "ok", nil, observe("charter", "unit", "U", "Firm:Boss:100:active"))
	acquire := wire.Command{Op: "acquire", ID: "A", Ref: "B", Key: "S", Kind: "transfer", Actor: "M"}
	h.step(acquire, "waiting", nil, observe("treasury", "wire", "S", "F:4:1:2:M:W:X:posted"))
	h.step(acquire, "ok", nil, observe("treasury", "wire", "S", "F:4:1:2:M:W:X:final"))
	h.apply(wire.Command{Op: "split", ID: "L", Ref: "A", Amount: 5, Day: 1, Units: 1, Kind: "point"},
		wire.Command{Op: "submit", ID: "A"})
	h.step(wire.Command{Op: "return", ID: "A"}, "ok", nil, &exchange{"charter", wire.Command{Op: "receipt", ID: "A", Key: "recognition"}, wire.Result{Code: "missing"}})
	h.step(wire.Command{Op: "line", ID: "L"}, "ok", rows{"L": "A:5:1:1:point:planned:0:0"}, nil)
}
