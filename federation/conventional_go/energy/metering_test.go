package energy_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"network/group/energy"
	"network/wire"
)

type command = wire.Command

type history struct {
	t      *testing.T
	handle wire.Handler
	state  []byte
}

func (h *history) check(c command, code string, rows map[string]string, peer wire.Call) {
	h.t.Helper()
	before := bytes.Clone(h.state)
	called := false
	next, r := h.handle(h.state, c, func(to string, request command) wire.Result {
		if called || peer == nil {
			h.t.Fatalf("unexpected call %s %+v", to, request)
		}
		called = true
		return peer(to, request)
	})
	if called != (peer != nil) {
		h.t.Fatalf("%+v: expected peer call", c)
	}
	if r.Code != code || (rows == nil) != (r.Rows == nil) || !maps.Equal(rows, r.Rows) {
		h.t.Fatalf("%+v returned %+v, want %s %#v", c, r, code, rows)
	}
	if (rows != nil || code != "ok") && !bytes.Equal(next, before) {
		h.t.Fatalf("%+v changed state", c)
	}
	h.state = next
}

func (h *history) step(c command, code string) {
	h.t.Helper()
	h.check(c, code, nil, nil)
}

func (h *history) read(c command, value string) {
	h.t.Helper()
	h.check(c, "ok", map[string]string{c.ID: value}, nil)
}

func (h *history) peer(c command, code, to string, want command, status, value string) {
	h.t.Helper()
	h.check(c, code, nil, func(service string, got command) wire.Result {
		if service != to || want != got {
			h.t.Fatalf("got %s %+v, want %s %+v", service, got, to, want)
		}
		r := wire.Result{Code: status}
		if value != "" {
			r.Rows = map[string]string{got.ID: value}
		}
		return r
	})
}

func TestReviewAndCorrection(t *testing.T) {
	h := history{t: t, handle: energy.Metering}
	install := command{Op: "install", ID: "m", Ref: "f", Actor: "op", Amount: 100}
	facility := command{Op: "facility", ID: "f"}
	h.peer(install, "deferred", "outage", facility, "offline", "")
	h.peer(install, "conflict", "outage", facility, "ok", "a:u:c:2:k:down:0")
	h.peer(install, "ok", "outage", facility, "ok", "a:u:c:2:k:operating:0")
	h.step(command{Op: "install", ID: "other", Ref: "f"}, "duplicate")
	h.step(command{Op: "upgrade", ID: "m", Actor: "other"}, "conflict")
	h.step(command{Op: "packet", ID: "a", Ref: "m", Day: 1, Version: 2, Tax: 110}, "upgrade")
	h.step(command{Op: "isolate", ID: "m"}, "ok")
	h.step(command{Op: "upgrade", ID: "m", Actor: "other"}, "denied")
	h.step(command{Op: "upgrade", ID: "m", Actor: "op"}, "ok")
	h.step(command{Op: "reconnect", ID: "m"}, "ok")
	h.step(command{Op: "packet", ID: "a", Ref: "m", Day: 1, Version: 1, Tax: 1}, "invalid")
	h.step(command{Op: "packet", ID: "a", Ref: "m", Day: 1, Version: 2, Amount: 20, Tax: 100}, "ok")
	h.step(command{Op: "packet", ID: "b", Ref: "m", Day: 1, Version: 3}, "duplicate")
	h.step(command{Op: "packet", ID: "b", Ref: "m", Day: 3, Version: 2, Amount: 19, Tax: 100}, "ok")
	h.step(command{Op: "window", ID: "w", Ref: "m", Day: 96, Units: 2}, "invalid")
	h.step(command{Op: "window", ID: "w", Ref: "m", Day: 1, Units: 4}, "ok")
	h.step(command{Op: "window", ID: "x", Ref: "m", Day: 2, Units: 2}, "gap")
	h.step(command{Op: "window", ID: "x", Ref: "m", Day: 1, Units: 2}, "pending")
	h.step(command{Op: "adjust", ID: "r", Ref: "a", Actor: "op", Amount: 101}, "frozen")
	h.step(command{Op: "estimate", ID: "e", Ref: "w", Day: 2, Actor: "op", Amount: 10}, "ok")
	h.step(command{Op: "estimate", ID: "d", Ref: "w", Day: 4, Actor: "op"}, "quota")
	h.check(command{Op: "gaps", ID: "w"}, "ok", map[string]string{"3": "suspect", "4": "missing"}, nil)
	h.step(command{Op: "propose", ID: "w", Actor: "op"}, "incomplete")
	h.step(command{Op: "packet", ID: "d", Ref: "m", Day: 4, Amount: 1}, "ok")
	h.step(command{Op: "isolate", ID: "m"}, "ok")
	h.step(command{Op: "validate", ID: "b", Actor: "op"}, "separation")
	h.step(command{Op: "validate", ID: "b", Actor: "check"}, "ok")
	h.step(command{Op: "propose", ID: "w", Actor: "op"}, "ok")
	h.step(command{Op: "cancel", ID: "w"}, "ok")
	h.read(command{Op: "period", ID: "w"}, "m:1:4:cancelled:1:10")
	h.step(command{Op: "window", ID: "x", Ref: "m", Day: 1, Units: 2}, "ok")
	h.step(command{Op: "propose", ID: "x", Actor: "op"}, "quota")
	h.step(command{Op: "cancel", ID: "x"}, "ok")
	h.step(command{Op: "adjust", ID: "r", Ref: "e", Actor: "op", Amount: 7, Tax: 9}, "ok")
	h.check(command{Op: "trace", ID: "e"}, "ok", map[string]string{"e": "-:replaced", "r": "e:valid"}, nil)
	h.step(command{Op: "window", ID: "y", Ref: "m", Day: 1, Units: 4}, "ok")
	h.step(command{Op: "propose", ID: "y", Actor: "op"}, "ok")
	h.step(command{Op: "seal", ID: "y", Actor: "op"}, "separation")
	h.step(command{Op: "seal", ID: "y", Actor: "check"}, "ok")
	h.read(command{Op: "consumption", ID: "y"}, "u:f:1:4:47:209:1:0")
	h.read(command{Op: "consumption", ID: "y", Version: 1}, "u:f:1:4:-162")
	h.read(command{Op: "reading", ID: "b", Version: 1}, "m:3:-81:valid")
	h.step(command{Op: "adjust", ID: "z", Ref: "r", Actor: "op"}, "sealed")
}

// A child owns one host session so the fault cuts really terminate the
// writer. All sessions use the same isolated directory.
func TestMeterHost(t *testing.T) {
	if os.Getenv("ENERGY_METER_CHILD") != "1" {
		return
	}
	facility := func(p []byte, c command, _ wire.Call) ([]byte, wire.Result) {
		return p, wire.Result{Code: "ok", Rows: map[string]string{c.ID: "a:u:c:2:k:operating:0"}}
	}
	wire.Extend(map[string]wire.Handler{"metering": energy.Metering, "outage": facility},
		func(string, string, command) bool { return false },
		func(a, b string, c command) bool { return a == "metering" && b == "outage" && c.Op == "facility" },
		func(string, wire.Result) bool { return false })
	wire.Run(nil, nil)
	os.Exit(0)
}

type envelope struct {
	command
	Service, Cut string
	Format       int
}

func TestMigrationRecovery(t *testing.T) {
	dir := t.TempDir()
	run := func(c command, format int, cut string, exit int) wire.Result {
		t.Helper()
		input, err := json.Marshal(envelope{c, "metering", cut, format})
		if err != nil {
			t.Fatal(err)
		}
		child := exec.Command(os.Args[0], "-test.run=^TestMeterHost$")
		child.Dir = dir
		child.Env = append(os.Environ(), "ENERGY_METER_CHILD=1")
		child.Stdin = bytes.NewReader(input)
		output, err := child.CombinedOutput()
		if child.ProcessState == nil || child.ProcessState.ExitCode() != exit {
			t.Fatalf("%+v: %v %s", c, err, output)
		}
		if exit != 0 {
			return wire.Result{}
		}
		var r wire.Result
		if err := json.Unmarshal(output, &r); err != nil {
			t.Fatalf("%v: %s", err, output)
		}
		return r
	}
	evidence := func() []byte {
		raw, err := os.ReadFile(filepath.Join(dir, "metering.json"))
		if err != nil {
			t.Fatal(err)
		}
		var env struct{ Payload []byte }
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		return env.Payload
	}
	for _, c := range []command{
		{Op: "install", ID: "m", Ref: "f", Actor: "op", Amount: 10},
		{Op: "install", ID: "n", Ref: "g", Actor: "op", Amount: 10},
		{Op: "packet", ID: "a", Ref: "m", Day: 1, Amount: 0},
		{Op: "packet", ID: "b", Ref: "n", Day: 1, Amount: 1},
		{Op: "adjust", ID: "c", Ref: "a", Amount: 4, Actor: "op"},
		{Op: "window", ID: "w", Ref: "m", Day: 1, Units: 1},
		{Op: "propose", ID: "w", Actor: "op"},
		{Op: "seal", ID: "w", Actor: "review"},
		{Op: "isolate", ID: "m"},
	} {
		if r := run(c, 1, "", 0); r.Code != "ok" {
			t.Fatalf("%+v: %+v", c, r)
		}
	}
	before := evidence()
	if bytes.Count(before, []byte(`"Consumption":`)) != 3 || bytes.Contains(before, []byte(`"Directional":`)) {
		t.Fatalf("before: %s", before)
	}
	upgrade := command{Op: "upgrade", ID: "m", Actor: "op"}
	run(upgrade, 2, "prepared", 74)
	if !bytes.Equal(before, evidence()) {
		t.Fatal("uncommitted migration became visible")
	}
	run(upgrade, 2, "after", 75)
	after := evidence()
	if bytes.Count(after, []byte(`"Directional":`)) != 2 || !bytes.Contains(after, []byte(`"Consumption":1`)) {
		t.Fatalf("after: %s", after)
	}
	if r := run(upgrade, 2, "", 0); r.Code != "conflict" {
		t.Fatal(r)
	}
	for c, want := range map[command]string{
		{Op: "reading", ID: "a", Version: 1}:     "m:1:0:replaced",
		{Op: "reading", ID: "b"}:                 "n:1:1:valid:1:0",
		{Op: "consumption", ID: "w", Version: 1}: "u:f:1:1:4",
		{Op: "consumption", ID: "w"}:             "u:f:1:1:4:0:4:0",
	} {
		if r := run(c, 1, "", 0); r.Rows[c.ID] != want {
			t.Fatalf("%+v: %+v", c, r)
		}
	}
	if r := run(command{Op: "series", ID: "w"}, 2, "", 0); r.Rows["1"] != "4:0:valid" {
		t.Fatal(r)
	}
	if !bytes.Equal(after, evidence()) {
		t.Fatal("read changed payload")
	}
	if r := run(command{Op: "reconnect", ID: "m"}, 1, "", 0); r.Code != "ok" {
		t.Fatal(r)
	}
	if r := run(command{Op: "packet", ID: "d", Ref: "m", Day: 2, Version: 1, Amount: 6}, 1, "", 0); r.Code != "ok" {
		t.Fatal(r)
	}
	if !bytes.Contains(evidence(), []byte(`"Directional":{"Import":6,"Export":0}`)) {
		t.Fatal("legacy input stored as scalar")
	}
	t.Logf("before %s\nafter %s", before, after)
}
