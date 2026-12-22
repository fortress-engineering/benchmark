package energy

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"testing"

	"network/wire"
)

type command = wire.Command
type rows = map[string]string

type history struct {
	t        *testing.T
	handle   wire.Handler
	previous []byte
	peer     wire.Call
}

func (h *history) check(c command, code string, want rows) {
	h.t.Helper()
	original := bytes.Clone(h.previous)
	called := false
	next, r := h.handle(h.previous, c, func(service string, request command) wire.Result {
		if called || h.peer == nil {
			h.t.Fatalf("unexpected call %s %+v", service, request)
		}
		called = true
		return h.peer(service, request)
	})
	if r.Code != code || (r.Rows == nil) != (want == nil) || !maps.Equal(r.Rows, want) {
		h.t.Fatalf("%+v got %+v, want %s %v", c, r, code, want)
	}
	if (code != "ok" || want != nil) && !bytes.Equal(original, next) {
		h.t.Fatalf("%s changed snapshot", c.Op)
	}
	h.previous = next
}

func (h *history) ok(c command) { h.t.Helper(); h.check(c, "ok", nil) }
func (h *history) read(op, id string, want rows) {
	h.t.Helper()
	h.check(command{Op: op, ID: id}, "ok", want)
}

func TestIntervals(t *testing.T) {
	h := history{t: t, handle: Metering}
	install := command{Op: "install", ID: "M", Ref: "F", Actor: "Op", Amount: 10}
	h.peer = func(service string, c command) wire.Result {
		if service != "outage" || c != (command{Op: "facility", ID: "F"}) {
			t.Fatal(c)
		}
		return wire.Result{Code: "ok", Rows: rows{"F": "A:U:C:1:K:operating:0"}}
	}
	h.ok(install)
	h.peer = nil
	h.check(command{Op: "install", ID: "N", Ref: "F", Amount: -1}, "duplicate", nil)
	h.check(command{Op: "packet", ID: "a", Ref: "M", Day: 1, Amount: 11, Version: 2}, "upgrade", nil)
	h.ok(command{Op: "packet", ID: "a", Ref: "M", Day: 1, Amount: 8})
	h.ok(command{Op: "adjust", ID: "b", Ref: "a", Amount: 9, Actor: "Op"})
	h.check(command{Op: "adjust", ID: "c", Ref: "a", Actor: "Bad"}, "conflict", nil)
	h.ok(command{Op: "window", ID: "W", Ref: "M", Day: 1, Units: 4})
	h.read("gaps", "W", rows{"1": "suspect", "2": "missing", "3": "missing", "4": "missing"})
	h.check(command{Op: "adjust", ID: "c", Ref: "b", Amount: -1, Actor: "Op"}, "frozen", nil)
	h.check(command{Op: "validate", ID: "b", Actor: "Op"}, "separation", nil)
	h.ok(command{Op: "validate", ID: "b", Actor: "V"})
	h.ok(command{Op: "estimate", ID: "e", Ref: "W", Day: 2, Amount: 10, Actor: "Op"})
	h.check(command{Op: "estimate", ID: "f", Ref: "W", Day: 3, Amount: 11, Actor: "Op"}, "invalid", nil)
	h.check(command{Op: "estimate", ID: "f", Ref: "W", Day: 3, Amount: 1, Actor: "Op"}, "quota", nil)
	h.ok(command{Op: "packet", ID: "d", Ref: "M", Day: 4, Amount: 2})
	h.ok(command{Op: "packet", ID: "c", Ref: "M", Day: 3, Amount: 8})
	h.read("gaps", "W", rows{})
	h.ok(command{Op: "propose", ID: "W", Actor: "Op"})
	h.ok(command{Op: "cancel", ID: "W"})
	h.read("period", "W", rows{"W": "M:1:4:cancelled:1:10"})
	h.ok(command{Op: "window", ID: "Short", Ref: "M", Day: 1, Units: 2})
	h.check(command{Op: "propose", ID: "Short", Actor: "Op"}, "quota", nil)
	h.ok(command{Op: "cancel", ID: "Short"})
	h.ok(command{Op: "window", ID: "Full", Ref: "M", Day: 1, Units: 4})
	h.ok(command{Op: "propose", ID: "Full", Actor: "Op"})
	h.check(command{Op: "seal", ID: "Full", Actor: "Op"}, "separation", nil)
	h.ok(command{Op: "seal", ID: "Full", Actor: "V"})
	h.check(command{Op: "packet", ID: "x", Ref: "M", Day: 1, Version: 7}, "sealed", nil)
	h.check(command{Op: "adjust", ID: "x", Ref: "b", Actor: "Bad"}, "denied", nil)
	h.ok(command{Op: "isolate", ID: "M"})
	h.check(command{Op: "upgrade", ID: "M", Actor: "Bad"}, "denied", nil)
	h.ok(command{Op: "upgrade", ID: "M", Actor: "Op"})
	h.read("trace", "a", rows{"a": "-:replaced", "b": "a:valid"})
	h.read("reading", "a", rows{"a": "M:1:8:replaced:8:0"})
	h.read("consumption", "Full", rows{"Full": "U:F:1:4:29:0:10:1"})
	h.read("series", "Full", rows{"1": "9:0:valid", "2": "10:0:estimated", "3": "8:0:valid", "4": "2:0:valid"})
	h.ok(command{Op: "reconnect", ID: "M"})
	h.ok(command{Op: "packet", ID: "old", Ref: "M", Day: 5, Amount: 1, Version: 1})
	h.ok(command{Op: "packet", ID: "new", Ref: "M", Day: 6, Amount: 2, Tax: 10, Version: 2})
	h.check(command{Op: "reading", ID: "new", Version: 1}, "ok", rows{"new": "M:6:-8:valid"})
	h.ok(command{Op: "window", ID: "N", Ref: "M", Day: 5, Units: 2})
	h.ok(command{Op: "propose", ID: "N", Actor: "Op"})
	h.ok(command{Op: "seal", ID: "N", Actor: "V"})
	h.check(command{Op: "consumption", ID: "N", Version: 1}, "ok", rows{"N": "U:F:5:6:-7"})
	h.read("consumption", "N", rows{"N": "U:F:5:6:3:10:1:0"})
}

func TestMeterHost(t *testing.T) {
	if os.Getenv("ENERGY_TEST_HOST") != "1" {
		t.Skip("child only")
	}
	outage := func(prev []byte, c command, call wire.Call) ([]byte, wire.Result) {
		return prev, wire.Result{Code: "ok", Rows: rows{c.ID: "A:U:C:1:K:operating:0"}}
	}
	wire.Extend(map[string]wire.Handler{"metering": Metering, "outage": outage},
		func(string, string, command) bool { return false },
		func(from, to string, c command) bool {
			return from == "metering" && to == "outage" && c.Op == "facility"
		}, nil)
	wire.Run(nil, nil)
}

func TestInterruptedMigration(t *testing.T) {
	dir := t.TempDir()
	run := func(c command, format int, cut string) rows {
		t.Helper()
		input, err := json.Marshal(struct {
			wire.Command
			Service, Cut string
			Format       int
		}{c, "metering", cut, format})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestMeterHost$")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "ENERGY_TEST_HOST=1")
		cmd.Stdin = bytes.NewReader(input)
		out, err := cmd.CombinedOutput()
		if cut == "prepared" && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 74 {
			return nil
		}
		if err != nil || cut != "" {
			t.Fatalf("child: %v %s", err, out)
		}
		var result wire.Result
		if json.NewDecoder(bytes.NewReader(out)).Decode(&result) != nil || result.Code != "ok" {
			t.Fatalf("%+v: %s", c, out)
		}
		return result.Rows
	}
	payload := func() []byte {
		t.Helper()
		raw, err := os.ReadFile(dir + "/metering.json")
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct{ Payload []byte }
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatal(err)
		}
		return envelope.Payload
	}
	for _, id := range []string{"A", "B"} {
		run(command{Op: "install", ID: id, Ref: "F" + id, Actor: "O", Amount: 10}, 1, "")
		run(command{Op: "packet", ID: id, Ref: id, Day: 1, Amount: 4}, 1, "")
	}
	run(command{Op: "isolate", ID: "A"}, 1, "")
	before := payload()
	if !bytes.Contains(before, []byte(`"Scalar":{"A":4}`)) {
		t.Fatal("missing original scalar")
	}
	upgrade := command{Op: "upgrade", ID: "A", Actor: "O"}
	run(upgrade, 2, "prepared")
	legacy := command{Op: "reading", ID: "A", Version: 1}
	if run(legacy, 1, "")["A"] != "A:1:4:valid" || !bytes.Equal(payload(), before) {
		t.Fatal("staged migration visible")
	}
	run(upgrade, 2, "")
	after := payload()
	if bytes.Contains(after, []byte(`"Scalar":{"A":4}`)) || !bytes.Contains(after, []byte(`"Directional":{"A":{"Import":4,"Export":0}}`)) || !bytes.Contains(after, []byte(`"Scalar":{"B":4}`)) {
		t.Fatal("wrong mixed layout")
	}
	if run(legacy, 1, "")["A"] != "A:1:4:valid" || run(command{Op: "reading", ID: "B"}, 2, "")["B"] != "B:1:4:valid:4:0" || !bytes.Equal(after, payload()) {
		t.Fatal("mixed readers modified payload")
	}
}
