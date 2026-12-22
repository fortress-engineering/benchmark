package reporting

import (
	"bytes"
	"reflect"
	"testing"

	"network/wire"
)

type history struct {
	t       *testing.T
	handler wire.Handler
	state   []byte
	peer    wire.Call
}

func (h *history) expect(service string, want wire.Command, response wire.Result) {
	h.t.Helper()
	h.peer = func(target string, c wire.Command) wire.Result {
		if target != service || c != want {
			h.t.Fatalf("got %s %+v, expected %s %+v", target, c, service, want)
		}
		h.peer = nil
		return response
	}
}

func (h *history) check(c wire.Command, code string, rows map[string]string) {
	h.t.Helper()
	old := bytes.Clone(h.state)
	next, reply := h.handler(h.state, c, func(service string, request wire.Command) wire.Result {
		if h.peer == nil {
			h.t.Fatalf("unexpected %s request %+v", service, request)
		}
		return h.peer(service, request)
	})
	if h.peer != nil {
		h.t.Fatalf("%+v skipped expected peer", c)
	}
	if reply.Code != code || !reflect.DeepEqual(reply.Rows, rows) {
		h.t.Fatalf("%+v returned %#v, want %s %#v", c, reply, code, rows)
	}
	if (code != "ok" || rows != nil) && !bytes.Equal(old, next) {
		h.t.Fatalf("%+v replaced snapshot", c)
	}
	h.state = next
}

func (h *history) commit(commands ...wire.Command) {
	h.t.Helper()
	for _, c := range commands {
		h.check(c, "ok", nil)
	}
}

func (h *history) read(op, id, value string) {
	h.t.Helper()
	h.check(wire.Command{Op: op, ID: id}, "ok", map[string]string{id: value})
}

func record(id, value string) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: value}}
}

func submitted(t *testing.T) *history {
	h := &history{t: t, handler: Recognition}
	h.expect("charter", wire.Command{Op: "unit", ID: "U"}, record("U", "C:S:300:active"))
	h.commit(wire.Command{Op: "book", ID: "B", Ref: "U", Actor: "owner"})
	h.expect("sales", wire.Command{Op: "receivable", ID: "I"}, record("I", "sale:buyer:123:11:20:0:0:0:open"))
	h.commit(wire.Command{Op: "acquire", ID: "A", Ref: "B", Key: "I", Kind: "trade", Actor: "maker"},
		wire.Command{Op: "split", ID: "z", Ref: "A", Amount: 4, Day: 1, Units: 2, Kind: "straight"},
		wire.Command{Op: "split", ID: "a", Ref: "A", Amount: 4, Day: 1, Units: 2, Kind: "point"},
		wire.Command{Op: "submit", ID: "A"})
	h.read("line", "a", "A:4:1:2:point:awaiting:6:0")
	h.read("line", "z", "A:4:1:2:straight:awaiting:5:0")
	return h
}

func TestLostAuthorizationAndReturn(t *testing.T) {
	h := submitted(t)
	authorize := wire.Command{Op: "authorize", ID: "A", Key: "M", Actor: "owner"}
	sign := wire.Command{Op: "sign", ID: "A", Key: "recognition", Ref: "M", Site: "U", Actor: "owner", Kind: "report", Amount: 11}
	receipt := wire.Command{Op: "receipt", ID: "A", Key: "recognition"}
	h.expect("charter", sign, wire.Result{Code: "offline"})
	h.check(authorize, "deferred", nil)
	h.expect("charter", receipt, wire.Result{Code: "missing"})
	h.commit(wire.Command{Op: "return", ID: "A"})
	h.read("line", "z", "A:4:1:2:straight:planned:0:0")
	h.commit(wire.Command{Op: "submit", ID: "A"})
	h.expect("charter", sign, wire.Result{Code: "lost"})
	h.check(authorize, "deferred", nil)
	h.expect("charter", receipt, record("A", "M:U:owner:report:11:1"))
	h.check(wire.Command{Op: "return", ID: "A"}, "signed", nil)
	h.expect("charter", sign, wire.Result{Code: "ok"})
	h.commit(authorize)
	h.read("origin", "A", "B:trade:I:maker:11:active")
}

func TestOpenCutMigrationAndRetrospectiveCredit(t *testing.T) {
	h := submitted(t)
	h.expect("charter", wire.Command{Op: "sign", ID: "A", Key: "recognition", Ref: "M", Site: "U", Actor: "owner", Kind: "report", Amount: 11}, wire.Result{Code: "ok"})
	h.commit(wire.Command{Op: "authorize", ID: "A", Actor: "owner", Key: "M"},
		wire.Command{Op: "deliver", ID: "a", Day: 1},
		wire.Command{Op: "cut", ID: "June", Day: 1},
		wire.Command{Op: "calculate", ID: "x", Ref: "June", Key: "z"})
	h.check(wire.Command{Op: "seal", ID: "June"}, "incomplete", nil)
	h.check(wire.Command{Op: "roll", ID: "June"}, "upgrade", nil)
	if bytes.Contains(h.state, []byte(`"Pricing"`)) {
		t.Fatal("legacy agreement contained revision pricing")
	}
	h.commit(wire.Command{Op: "migrate"})
	if !bytes.Contains(h.state, []byte(`"Pricing":{"Original":11,"Current":11,"Revision":1}`)) || bytes.Contains(h.state, []byte(`"Price":11`)) {
		t.Fatal("price was not replaced")
	}
	h.check(wire.Command{Op: "line", ID: "a", Version: 1}, "ok", map[string]string{"a": "A:4:1:2:point:delivered:6"})
	h.read("origin", "A", "B:trade:I:maker:11:active")
	h.commit(wire.Command{Op: "propose", ID: "cut", Ref: "A", Actor: "maker", Amount: 5},
		wire.Command{Op: "propose", ID: "alt", Ref: "A", Actor: "maker", Amount: 7},
		wire.Command{Op: "propose", ID: "tiny", Ref: "A", Actor: "maker", Amount: 1})
	apply := wire.Command{Op: "apply", ID: "cut", Actor: "owner"}
	h.check(apply, "pending", nil)
	h.commit(wire.Command{Op: "calculate", ID: "y", Ref: "June", Key: "a"}, wire.Command{Op: "seal", ID: "June"})
	h.check(wire.Command{Op: "apply", ID: "tiny", Actor: "owner"}, "small", nil)
	h.commit(apply)
	h.check(wire.Command{Op: "apply", ID: "alt", Actor: "owner"}, "stale", nil)
	h.read("revision", "A", "2:5:11")
	h.read("position", "A", "5:8:-3")
	h.commit(wire.Command{Op: "advance", Day: 2}, wire.Command{Op: "cut", ID: "July", Day: 2},
		wire.Command{Op: "calculate", ID: "x2", Ref: "July", Key: "z"},
		wire.Command{Op: "calculate", ID: "y2", Ref: "July", Key: "a"}, wire.Command{Op: "seal", ID: "July"})
	h.read("position", "A", "5:5:0")
	h.check(wire.Command{Op: "roll", ID: "June"}, "ok", map[string]string{"x": "B:A:z:2", "y": "B:A:a:6"})
	h.check(wire.Command{Op: "roll", ID: "July"}, "ok", map[string]string{"x2": "B:A:z:0", "y2": "B:A:a:-3"})
	h.expect("subscription", wire.Command{Op: "invoice", ID: "I"}, record("I", "sub:1:2:3:4:50:8:9:0:41:open"))
	h.commit(wire.Command{Op: "acquire", ID: "A2", Ref: "B", Key: "I", Kind: "term", Actor: "maker"})
	h.read("revision", "A2", "1:50:50")
}

func TestTransferAcquisitionAndVoiding(t *testing.T) {
	h := &history{t: t, handler: Recognition}
	h.expect("charter", wire.Command{Op: "unit", ID: "U"}, record("U", "C:S:300:active"))
	h.commit(wire.Command{Op: "book", ID: "B", Ref: "U", Actor: "owner"})
	acquire := wire.Command{Op: "acquire", ID: "A", Ref: "B", Kind: "transfer", Key: "W", Actor: "maker"}
	source := wire.Command{Op: "wire", ID: "W"}
	h.expect("treasury", source, record("W", "route:33:4:1:P:M:Q:posted"))
	h.check(acquire, "waiting", nil)
	h.expect("treasury", source, record("W", "route:33:4:1:P:M:Q:final"))
	h.commit(acquire, wire.Command{Op: "split", ID: "L", Ref: "A", Amount: 25, Day: 1, Units: 1, Kind: "point"})
	acquire.ID = "next"
	h.check(acquire, "duplicate", nil)
	h.commit(wire.Command{Op: "cancel", ID: "A", Actor: "maker"})
	h.read("line", "L", "A:25:1:1:point:void:0:0")
	h.expect("treasury", source, record("W", "route:33:4:1:P:M:Q:final"))
	h.commit(acquire)
	h.read("origin", "next", "B:transfer:W:maker:33:draft")
}

func TestAbandonedCutDoesNotAffectCumulativeRevenue(t *testing.T) {
	h := submitted(t)
	h.expect("charter", wire.Command{Op: "sign", ID: "A", Key: "recognition", Ref: "M", Site: "U", Actor: "owner", Kind: "report", Amount: 11}, wire.Result{Code: "ok"})
	h.commit(wire.Command{Op: "authorize", ID: "A", Actor: "owner", Key: "M"},
		wire.Command{Op: "cut", ID: "early", Day: 1},
		wire.Command{Op: "calculate", ID: "m", Ref: "early", Key: "z"})
	h.check(wire.Command{Op: "deliver", ID: "a", Day: 1}, "pending", nil)
	h.commit(wire.Command{Op: "abandon", ID: "early"})
	h.read("movement", "m", "early:z:2:2:discarded")
	h.read("position", "A", "11:0:11")
	h.commit(wire.Command{Op: "cut", ID: "retry", Day: 1},
		wire.Command{Op: "calculate", ID: "n", Ref: "retry", Key: "z"},
		wire.Command{Op: "calculate", ID: "p", Ref: "retry", Key: "a"},
		wire.Command{Op: "seal", ID: "retry"})
	h.read("movement", "n", "retry:z:2:2:final")
	h.read("position", "A", "11:2:9")
}
