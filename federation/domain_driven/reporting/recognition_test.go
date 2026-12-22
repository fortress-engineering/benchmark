package reporting

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"testing"

	"network/wire"
)

type history struct {
	t       *testing.T
	handler wire.Handler
	data    []byte
}

func (h *history) check(c wire.Command, code string, rows map[string]string, call wire.Call) {
	h.t.Helper()
	before := bytes.Clone(h.data)
	contacts := 0
	next, result := h.handler(h.data, c, func(service string, peer wire.Command) wire.Result {
		contacts++
		if call == nil || contacts > 1 {
			h.t.Fatalf("unexpected contact on %v: %s %v", c, service, peer)
		}
		return call(service, peer)
	})
	if call != nil && contacts != 1 {
		h.t.Fatalf("expected contact on %v", c)
	}
	if code != result.Code || !reflect.DeepEqual(result.Rows, rows) {
		h.t.Fatalf("%v: got %+v, want %s %#v", c, result, code, rows)
	}
	if (code != "ok" || rows != nil) && !bytes.Equal(next, before) {
		h.t.Fatalf("changed payload on %v", c)
	}
	h.data = next
}

func (h *history) ok(c wire.Command) {
	h.t.Helper()
	h.check(c, "ok", nil, nil)
}

func (h *history) read(op, id, value string) {
	h.t.Helper()
	h.check(wire.Command{Op: op, ID: id}, "ok", map[string]string{id: value}, nil)
}

func (h *history) peer(c wire.Command, outcome, service string, request wire.Command, reply wire.Result) {
	h.t.Helper()
	h.check(c, outcome, nil, func(to string, got wire.Command) wire.Result {
		if service != to || request != got {
			h.t.Fatalf("got %s %v, want %s %v", to, got, service, request)
		}
		return reply
	})
}

func trade(t *testing.T) *history {
	h := &history{t: t, handler: Recognition}
	h.peer(wire.Command{Op: "book", ID: "b", Ref: "u", Actor: "controller"}, "ok", "charter", wire.Command{Op: "unit", ID: "u"}, wire.Result{Code: "ok", Rows: map[string]string{"u": "company:boss:99:active"}})
	h.peer(wire.Command{Op: "acquire", ID: "a", Ref: "b", Kind: "trade", Key: "sale", Actor: "maker"}, "ok", "sales", wire.Command{Op: "receivable", ID: "sale"}, wire.Result{Code: "ok", Rows: map[string]string{"sale": "s:c:24:11:5:1:1:1:open"}})
	return h
}

func TestAuthorizeRetryAndCredits(t *testing.T) {
	h := trade(t)
	h.check(wire.Command{Op: "roll", ID: "absent"}, "upgrade", nil, nil)
	for _, id := range []string{"z", "b", "a"} {
		h.ok(wire.Command{Op: "split", ID: id, Ref: "a", Amount: 1, Kind: "straight", Day: 1, Units: 1})
	}
	h.ok(wire.Command{Op: "submit", ID: "a"})
	h.read("line", "a", "a:1:1:1:straight:awaiting:4:0")
	h.read("line", "b", "a:1:1:1:straight:awaiting:4:0")
	h.read("line", "z", "a:1:1:1:straight:awaiting:3:0")
	authorize := wire.Command{Op: "authorize", ID: "a", Key: "m", Actor: "controller"}
	sign := wire.Command{Op: "sign", ID: "a", Ref: "m", Site: "u", Actor: "controller", Key: "recognition", Kind: "report", Amount: 11}
	h.peer(authorize, "deferred", "charter", sign, wire.Result{Code: "offline"})
	h.peer(authorize, "deferred", "charter", sign, wire.Result{Code: "lost"})
	h.peer(wire.Command{Op: "return", ID: "a"}, "signed", "charter", wire.Command{Op: "receipt", ID: "a", Key: "recognition"}, wire.Result{Code: "ok", Rows: map[string]string{"a": "m:u:controller:report:11:1"}})
	h.peer(authorize, "ok", "charter", sign, wire.Result{Code: "ok"})
	h.ok(wire.Command{Op: "cut", ID: "first", Day: 1})
	h.ok(wire.Command{Op: "migrate"})
	h.check(wire.Command{Op: "seal", ID: "first"}, "incomplete", nil, nil)
	for _, line := range []string{"a", "b", "z"} {
		h.ok(wire.Command{Op: "calculate", ID: line, Ref: "first", Key: line})
	}
	h.ok(wire.Command{Op: "seal", ID: "first"})
	h.read("position", "a", "11:11:0")
	for id, amount := range map[string]int{"tiny": 2, "good": 6, "stale": 5} {
		h.ok(wire.Command{Op: "propose", ID: id, Ref: "a", Actor: "other", Amount: amount})
	}
	h.check(wire.Command{Op: "apply", ID: "tiny", Actor: "controller"}, "small", nil, nil)
	h.ok(wire.Command{Op: "apply", ID: "good", Actor: "controller"})
	h.check(wire.Command{Op: "apply", ID: "stale", Actor: "controller"}, "stale", nil, nil)
	h.read("position", "a", "6:11:-5")
	h.read("revision", "a", "2:6:11")
	h.check(wire.Command{Op: "roll", ID: "first"}, "ok", map[string]string{"a": "b:a:a:4", "b": "b:a:b:4", "z": "b:a:z:3"}, nil)
	h.ok(wire.Command{Op: "advance", Day: 2})
	h.ok(wire.Command{Op: "cut", ID: "next", Day: 2})
	h.ok(wire.Command{Op: "calculate", ID: "e", Ref: "next", Key: "a"})
	h.read("movement", "e", "next:a:-2:2:provisional")
	h.ok(wire.Command{Op: "abandon", ID: "next"})
	h.read("movement", "e", "next:a:-2:2:discarded")
	h.read("position", "a", "6:11:-5")
}

// Run the migration and the legacy readers in separate processes. Simulate
// loss of the migration before installation by discarding its returned copy.
func TestMigrationRestart(t *testing.T) {
	if op := os.Getenv("REPORTING_TEST_CHILD_OP"); op != "" {
		var snapshot []byte
		if err := json.NewDecoder(os.Stdin).Decode(&snapshot); err != nil {
			panic(err)
		}
		next, result := Recognition(snapshot, wire.Command{Op: op, ID: "a", Version: 1}, nil)
		if result.Code != "ok" {
			panic(result.Code)
		}
		if op == "line" && (!bytes.Equal(next, snapshot) || result.Rows["a"] != "a:2:1:3:point:planned:0") {
			panic("legacy read failed")
		}
		if err := json.NewEncoder(os.Stdout).Encode(next); err != nil {
			panic(err)
		}
		os.Exit(0)
	}
	restart := func(op string, b []byte) []byte {
		cmd := exec.Command(os.Args[0], "-test.run=^TestMigrationRestart$")
		cmd.Env = append(os.Environ(), "REPORTING_TEST_CHILD_OP="+op)
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		cmd.Stdin = bytes.NewReader(raw)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		var next []byte
		if err := json.Unmarshal(out, &next); err != nil {
			t.Fatal(err)
		}
		return next
	}
	h := trade(t)
	h.ok(wire.Command{Op: "split", ID: "a", Ref: "a", Amount: 2, Day: 1, Units: 3, Kind: "point"})
	before := restart("line", h.data)
	discarded := restart("migrate", before)
	after := restart("migrate", restart("line", before))
	if !bytes.Equal(after, discarded) || !bytes.Equal(after, restart("line", after)) {
		t.Fatal("restart changed snapshot")
	}
	if !bytes.Contains(before, []byte(`"Price":11`)) || bytes.Contains(before, []byte(`"Consideration"`)) ||
		bytes.Contains(after, []byte(`"Price":11`)) || !bytes.Contains(after, []byte(`"Original":11,"Consideration":{"Current":11,"Revision":1}`)) {
		t.Fatal("price was not physically replaced")
	}
	h.data = after
	h.read("origin", "a", "b:trade:sale:maker:11:draft")
	h.peer(wire.Command{Op: "acquire", ID: "new", Ref: "b", Kind: "term", Key: "bill", Actor: "maker"}, "ok", "subscription", wire.Command{Op: "invoice", ID: "bill"}, wire.Result{Code: "ok", Rows: map[string]string{"bill": "c:2:1:4:2:88:10:3:2:83:open"}})
	h.read("revision", "new", "1:88:88")
	h.check(wire.Command{Op: "migrate"}, "conflict", nil, nil)
}

func TestCorruptStorage(t *testing.T) {
	h := trade(t)
	h.data[2] ^= 1
	defer func() {
		if recover() == nil {
			t.Fatal("corrupt ledger accepted")
		}
	}()
	Recognition(h.data, wire.Command{Op: "calendar"}, nil)
}

func TestTransferAndServiceTiming(t *testing.T) {
	h := trade(t)
	h.ok(wire.Command{Op: "cancel", ID: "a", Actor: "maker"})
	acquire := wire.Command{Op: "acquire", ID: "x", Ref: "b", Key: "w", Kind: "transfer", Actor: "maker"}
	request := wire.Command{Op: "wire", ID: "w"}
	h.peer(acquire, "waiting", "treasury", request, wire.Result{Code: "ok", Rows: map[string]string{"w": "f:17:3:7:m:right:n:posted"}})
	h.peer(acquire, "ok", "treasury", request, wire.Result{Code: "ok", Rows: map[string]string{"w": "f:17:3:7:m:right:n:final"}})
	h.ok(wire.Command{Op: "lock", ID: "b"})
	h.ok(wire.Command{Op: "split", ID: "old", Ref: "x", Amount: 15, Day: 1, Units: 1, Kind: "point"})
	h.ok(wire.Command{Op: "remove", ID: "old"})
	h.ok(wire.Command{Op: "split", ID: "p", Ref: "x", Amount: 1, Day: 1, Units: 3, Kind: "point"})
	h.ok(wire.Command{Op: "split", ID: "s", Ref: "x", Amount: 2, Day: 1, Units: 3, Kind: "straight"})
	h.ok(wire.Command{Op: "submit", ID: "x"})
	h.peer(wire.Command{Op: "return", ID: "x"}, "ok", "charter", wire.Command{Op: "receipt", ID: "x", Key: "recognition"}, wire.Result{Code: "missing"})
	h.read("line", "p", "x:1:1:3:point:planned:0:0")
	h.ok(wire.Command{Op: "submit", ID: "x"})
	h.peer(wire.Command{Op: "authorize", ID: "x", Key: "r", Actor: "controller"}, "ok", "charter", wire.Command{Op: "sign", ID: "x", Ref: "r", Key: "recognition", Actor: "controller", Kind: "report", Site: "u", Amount: 17}, wire.Result{Code: "ok"})
	h.ok(wire.Command{Op: "advance", Day: 3})
	h.ok(wire.Command{Op: "deliver", ID: "p", Day: 3})
	for _, cut := range []struct {
		name     string
		day      int
		position string
	}{{"two", 2, "17:7:10"}, {"three", 3, "17:17:0"}} {
		h.ok(wire.Command{Op: "cut", ID: cut.name, Day: cut.day})
		for _, line := range []string{"p", "s"} {
			h.ok(wire.Command{Op: "calculate", ID: cut.name + line, Ref: cut.name, Key: line})
		}
		h.ok(wire.Command{Op: "seal", ID: cut.name})
		h.read("position", "x", cut.position)
	}
	h.read("movement", "twop", "two:p:0:0:final")
	h.read("movement", "threep", "three:p:6:6:final")
	h.read("movement", "threes", "three:s:4:11:final")
}
