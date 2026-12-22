package reporting_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"

	"network/group/reporting"
	"network/wire"
)

type service struct {
	t       *testing.T
	handler wire.Handler
	payload []byte
}

func (s *service) transaction(c wire.Command, call wire.Call, want wire.Result) {
	s.t.Helper()
	before := bytes.Clone(s.payload)
	next, reply := s.handler(s.payload, c, call)
	if !reflect.DeepEqual(reply, want) {
		s.t.Fatalf("%+v gave %#v, want %#v", c, reply, want)
	}
	if (want.Code != "ok" || want.Rows != nil) && !bytes.Equal(before, next) {
		s.t.Fatalf("unexpected write on %+v", c)
	}
	s.payload = next
}

func (s *service) command(c wire.Command, code string) {
	s.t.Helper()
	s.transaction(c, nil, wire.Result{Code: code})
}

func (s *service) ok(commands ...wire.Command) {
	s.t.Helper()
	for _, c := range commands {
		s.command(c, "ok")
	}
}

func (s *service) read(c wire.Command, rows map[string]string) {
	s.t.Helper()
	s.transaction(c, nil, wire.Result{Code: "ok", Rows: rows})
}

func (s *service) peer(c wire.Command, name string, request wire.Command, reply wire.Result, code string) {
	s.t.Helper()
	called := false
	s.transaction(c, func(service string, got wire.Command) wire.Result {
		if called || service != name || got != request {
			s.t.Fatalf("unexpected call to %s %+v, want %s %+v", service, got, name, request)
		}
		called = true
		return reply
	}, wire.Result{Code: code})
	if !called {
		s.t.Fatalf("no call for %+v", c)
	}
}

func revenue(t *testing.T) *service {
	t.Helper()
	s := &service{t: t, handler: reporting.Recognition}
	s.peer(wire.Command{Op: "book", ID: "B", Ref: "U", Actor: "boss"}, "charter", wire.Command{Op: "unit", ID: "U"},
		wire.Result{Code: "ok", Rows: map[string]string{"U": "C:supervisor:100:active"}}, "ok")
	s.peer(wire.Command{Op: "acquire", ID: "A", Ref: "B", Key: "I", Actor: "maker", Kind: "trade"},
		"sales", wire.Command{Op: "receivable", ID: "I"},
		wire.Result{Code: "ok", Rows: map[string]string{"I": "sale:buyer:43:11:8:2:2:2:open"}}, "ok")
	s.ok(
		wire.Command{Op: "split", ID: "Z", Ref: "A", Amount: 1, Day: 1, Units: 2, Kind: "point"},
		wire.Command{Op: "split", ID: "L", Ref: "A", Amount: 1, Day: 1, Units: 2, Kind: "straight"},
		wire.Command{Op: "submit", ID: "A"},
	)
	return s
}

func TestSubmissionFaultsAndSourceCustody(t *testing.T) {
	s := revenue(t)
	s.command(wire.Command{Op: "acquire", ID: "other", Ref: "B", Key: "I", Kind: "trade", Actor: "boss"}, "duplicate")
	s.read(wire.Command{Op: "line", ID: "L", Version: 1}, map[string]string{"L": "A:1:1:2:straight:awaiting:6"})
	s.peer(wire.Command{Op: "return", ID: "A"}, "charter", wire.Command{Op: "receipt", ID: "A", Key: "recognition"},
		wire.Result{Code: "missing"}, "ok")
	s.read(wire.Command{Op: "line", ID: "Z"}, map[string]string{"Z": "A:1:1:2:point:planned:0:0"})
	s.ok(wire.Command{Op: "remove", ID: "L"}, wire.Command{Op: "cancel", ID: "A", Actor: "maker"})
	s.read(wire.Command{Op: "line", ID: "Z"}, map[string]string{"Z": "A:1:1:2:point:void:0:0"})
	s.peer(wire.Command{Op: "acquire", ID: "other", Ref: "B", Key: "I", Kind: "trade", Actor: "maker"},
		"sales", wire.Command{Op: "receivable", ID: "I"}, wire.Result{Code: "offline"}, "deferred")
}

func checkPrice(t *testing.T, data []byte, id string, current, revision, original int) {
	t.Helper()
	var doc struct {
		Data struct {
			Agreements map[string]struct {
				Price    any
				Original int
			}
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	a := doc.Data.Agreements[id]
	if revision == 0 {
		if a.Price != json.Number(strconv.Itoa(original)) || a.Original != 0 {
			t.Fatalf("legacy price: %#v", a)
		}
		return
	}
	if a.Original != original || !reflect.DeepEqual(a.Price, map[string]any{"Current": json.Number(strconv.Itoa(current)), "Revision": json.Number(strconv.Itoa(revision))}) {
		t.Fatalf("migrated price: %#v", a)
	}
}

func TestOpenCutMigrationAndCredit(t *testing.T) {
	s := revenue(t)
	authorize := wire.Command{Op: "authorize", ID: "A", Actor: "boss", Key: "M"}
	sign := wire.Command{Op: "sign", ID: "A", Ref: "M", Actor: "boss", Site: "U", Key: "recognition", Kind: "report", Amount: 11}
	s.peer(authorize, "charter", sign, wire.Result{Code: "lost"}, "deferred")
	s.peer(wire.Command{Op: "return", ID: "A"}, "charter", wire.Command{Op: "receipt", ID: "A", Key: "recognition"},
		wire.Result{Code: "ok", Rows: map[string]string{"A": "M:U:boss:report:11:1"}}, "signed")
	s.peer(authorize, "charter", sign, wire.Result{Code: "ok"}, "ok")
	s.ok(wire.Command{Op: "advance", Day: 3}, wire.Command{Op: "deliver", ID: "Z", Day: 1},
		wire.Command{Op: "cut", ID: "Q", Day: 2}, wire.Command{Op: "calculate", ID: "E", Ref: "Q", Key: "Z"})
	s.command(wire.Command{Op: "seal", ID: "Q"}, "incomplete")
	s.command(wire.Command{Op: "roll", ID: "Q"}, "upgrade")
	legacy := bytes.Clone(s.payload)
	checkPrice(t, legacy, "A", 0, 0, 11)
	s.ok(wire.Command{Op: "migrate"})
	checkPrice(t, s.payload, "A", 11, 1, 11)
	s.read(wire.Command{Op: "origin", ID: "A"}, map[string]string{"A": "B:trade:I:maker:11:active"})
	s.command(wire.Command{Op: "migrate"}, "conflict")
	s.ok(wire.Command{Op: "propose", ID: "P", Ref: "A", Actor: "maker", Amount: 7},
		wire.Command{Op: "propose", ID: "S", Ref: "A", Actor: "maker", Amount: 1})
	s.command(wire.Command{Op: "apply", ID: "P", Actor: "maker"}, "pending")
	s.ok(wire.Command{Op: "calculate", ID: "F", Ref: "Q", Key: "L"}, wire.Command{Op: "seal", ID: "Q"})
	s.command(wire.Command{Op: "apply", ID: "S", Actor: "boss"}, "small")
	s.ok(wire.Command{Op: "apply", ID: "P", Actor: "boss"})
	s.command(wire.Command{Op: "apply", ID: "S", Actor: "boss"}, "stale")
	checkPrice(t, s.payload, "A", 7, 2, 11)
	s.read(wire.Command{Op: "position", ID: "A"}, map[string]string{"A": "7:11:-4"})
	s.ok(wire.Command{Op: "cut", ID: "Q2", Day: 3}, wire.Command{Op: "calculate", ID: "G", Ref: "Q2", Key: "L"},
		wire.Command{Op: "calculate", ID: "H", Ref: "Q2", Key: "Z"}, wire.Command{Op: "seal", ID: "Q2"})
	s.read(wire.Command{Op: "roll", ID: "Q"}, map[string]string{"E": "B:A:Z:5", "F": "B:A:L:6"})
	s.read(wire.Command{Op: "roll", ID: "Q2"}, map[string]string{"G": "B:A:L:-2", "H": "B:A:Z:-2"})
	s.read(wire.Command{Op: "position", ID: "A"}, map[string]string{"A": "7:7:0"})
	s.peer(wire.Command{Op: "acquire", ID: "T", Ref: "B", Kind: "term", Key: "K", Actor: "maker"},
		"subscription", wire.Command{Op: "invoice", ID: "K"},
		wire.Result{Code: "ok", Rows: map[string]string{"K": "X:1:1:3:100:17:4:0:0:17:open"}}, "ok")
	checkPrice(t, s.payload, "T", 17, 1, 17)
	s.payload = legacy[:len(legacy)/2]
	s.command(wire.Command{Op: "migrate"}, "corrupt")
	s.payload = legacy
	s.ok(wire.Command{Op: "migrate"})
	s.read(wire.Command{Op: "revision", ID: "A"}, map[string]string{"A": "1:11:11"})
}
