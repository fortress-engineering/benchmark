package energy

import (
	"bytes"
	"encoding/json"
	"maps"
	"network/wire"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type cmd = wire.Command
type rows = map[string]string

type history struct {
	*testing.T
	handle wire.Handler
	call   wire.Call
	data   []byte
}

func (h *history) check(c cmd, code string, want rows) {
	h.Helper()
	before := bytes.Clone(h.data)
	next, r := h.handle(h.data, c, h.call)
	if r.Code != code || (want == nil) != (r.Rows == nil) || !maps.Equal(r.Rows, want) {
		h.Fatalf("%+v gave %#v, want %s %#v", c, r, code, want)
	}
	if (code != "ok" || want != nil) && !bytes.Equal(before, next) {
		h.Fatalf("%+v changed stored bytes", c)
	}
	h.data = next
}
func (h *history) ok(c cmd) { h.Helper(); h.check(c, "ok", nil) }
func (h *history) read(op, id, want string) {
	h.Helper()
	h.check(cmd{Op: op, ID: id}, "ok", rows{id: want})
}

func facility(service string, c cmd) wire.Result {
	if service != "outage" || c != (cmd{Op: "facility", ID: c.ID}) {
		panic("unexpected facility lookup")
	}
	return wire.Result{Code: "ok", Rows: rows{c.ID: "A:U:C:10:plant:operating:0"}}
}

func TestPeriodControls(t *testing.T) {
	h := history{T: t, handle: Metering, call: facility}
	h.ok(cmd{Op: "install", ID: "M", Ref: "F", Actor: "O", Amount: 10})
	h.check(cmd{Op: "install", ID: "N", Ref: "F", Actor: "N"}, "duplicate", nil)
	h.check(cmd{Op: "packet", ID: "R", Ref: "M", Version: 2, Day: 1, Tax: 11}, "upgrade", nil)
	h.ok(cmd{Op: "packet", ID: "R", Ref: "M", Day: 1, Amount: 9})
	h.check(cmd{Op: "packet", ID: "R2", Ref: "M", Day: 1, Version: 3}, "duplicate", nil)
	h.ok(cmd{Op: "adjust", ID: "S", Ref: "R", Actor: "O", Amount: 8})
	h.check(cmd{Op: "trace", ID: "R"}, "ok", rows{"R": "-:replaced", "S": "R:valid"})
	h.check(cmd{Op: "window", ID: "A", Ref: "M", Day: 96, Units: 2}, "invalid", nil)
	h.ok(cmd{Op: "window", ID: "A", Ref: "M", Day: 1, Units: 4})
	h.check(cmd{Op: "window", ID: "B", Ref: "M", Day: 2, Units: 4}, "gap", nil)
	h.check(cmd{Op: "window", ID: "B", Ref: "M", Day: 1, Units: 4}, "pending", nil)
	h.ok(cmd{Op: "estimate", ID: "E", Ref: "A", Day: 2, Amount: 10, Actor: "O"})
	h.check(cmd{Op: "estimate", ID: "T", Ref: "A", Day: 3, Actor: "O"}, "quota", nil)
	h.check(cmd{Op: "adjust", ID: "T", Ref: "E", Actor: "O", Amount: -1}, "frozen", nil)
	h.ok(cmd{Op: "cancel", ID: "A"})
	h.ok(cmd{Op: "window", ID: "B", Ref: "M", Day: 1, Units: 2})
	h.check(cmd{Op: "propose", ID: "B", Actor: "O"}, "quota", nil)
	h.ok(cmd{Op: "cancel", ID: "B"})
	h.ok(cmd{Op: "window", ID: "W", Ref: "M", Day: 1, Units: 4})
	h.ok(cmd{Op: "isolate", ID: "M"})
	h.ok(cmd{Op: "upgrade", ID: "M", Actor: "O"})
	h.ok(cmd{Op: "reconnect", ID: "M"})
	h.ok(cmd{Op: "packet", ID: "T", Ref: "M", Day: 4, Version: 2, Amount: 1, Tax: 10})
	h.check(cmd{Op: "gaps", ID: "W"}, "ok", rows{"3": "missing", "4": "suspect"})
	h.check(cmd{Op: "validate", ID: "T", Actor: "O"}, "separation", nil)
	h.ok(cmd{Op: "validate", ID: "T", Actor: "I"})
	h.ok(cmd{Op: "packet", ID: "U", Ref: "M", Day: 3, Version: 2, Amount: 9, Tax: 10})
	h.check(cmd{Op: "gaps", ID: "W"}, "ok", rows{})
	h.ok(cmd{Op: "propose", ID: "W", Actor: "O"})
	h.ok(cmd{Op: "cancel", ID: "W"})
	h.read("period", "W", "M:1:4:cancelled:1:10")
	h.ok(cmd{Op: "window", ID: "Z", Ref: "M", Day: 1, Units: 4})
	h.ok(cmd{Op: "propose", ID: "Z", Actor: "O"})
	h.check(cmd{Op: "seal", ID: "Z", Actor: "O"}, "separation", nil)
	h.ok(cmd{Op: "seal", ID: "Z", Actor: "I"})
	h.read("consumption", "Z", "U:F:1:4:28:20:10:1")
	h.check(cmd{Op: "consumption", ID: "Z", Version: 1}, "ok", rows{"Z": "U:F:1:4:8"})
	h.check(cmd{Op: "reading", ID: "T", Version: 1}, "ok", rows{"T": "M:4:-9:valid"})
	h.check(cmd{Op: "adjust", ID: "V", Ref: "T", Actor: "O"}, "sealed", nil)
}

// Use the real host in a fresh process at each stage. Only the facility
// directory is substituted. No test writes outside its temporary directory.
func TestMeterHost(t *testing.T) {
	if os.Getenv("ENERGY_TEST_HOST") != "yes" {
		t.Skip("subprocess only")
	}
	wire.Extend(map[string]wire.Handler{
		"metering": Metering,
		"outage":   func(data []byte, c cmd, _ wire.Call) ([]byte, wire.Result) { return data, facility("outage", c) },
	}, func(string, string, cmd) bool { return false }, func(from, to string, _ cmd) bool { return from == "metering" && to == "outage" }, nil)
	wire.Run(nil, nil)
	os.Exit(0)
}

func TestInterruptedUpgrade(t *testing.T) {
	dir := t.TempDir()
	run := func(status int, commands ...cmd) []wire.Result {
		t.Helper()
		var input, output bytes.Buffer
		for _, c := range commands {
			cut := ""
			if status == 74 {
				cut = "prepared"
			}
			format := 1
			if c.Op == "upgrade" || c.Version == 2 {
				format = 2
			}
			if err := json.NewEncoder(&input).Encode(struct {
				cmd
				Service, Cut string
				Format       int
			}{c, "metering", cut, format}); err != nil {
				t.Fatal(err)
			}
		}
		proc := exec.Command(os.Args[0], "-test.run=^TestMeterHost$")
		proc.Dir = dir
		proc.Env = append(os.Environ(), "ENERGY_TEST_HOST=yes")
		proc.Stdin = &input
		proc.Stdout = &output
		proc.Stderr = os.Stderr
		err := proc.Run()
		if proc.ProcessState == nil || proc.ProcessState.ExitCode() != status {
			t.Fatalf("host: %v", err)
		}
		if status != 0 {
			return nil
		}
		results := make([]wire.Result, len(commands))
		decoder := json.NewDecoder(&output)
		for i := range results {
			if err := decoder.Decode(&results[i]); err != nil || results[i].Code != "ok" {
				t.Fatalf("command %#v: %#v %v", commands[i], results[i], err)
			}
		}
		return results
	}
	payload := func() []byte {
		data, err := os.ReadFile(filepath.Join(dir, "metering.json"))
		if err != nil {
			t.Fatal(err)
		}
		var host struct{ Payload []byte }
		if err = json.Unmarshal(data, &host); err != nil {
			t.Fatal(err)
		}
		return host.Payload
	}
	run(0, cmd{Op: "install", ID: "M", Ref: "F", Actor: "O", Amount: 50}, cmd{Op: "install", ID: "N", Ref: "G", Actor: "P", Amount: 50},
		cmd{Op: "packet", ID: "X", Ref: "M", Day: 1, Amount: 0}, cmd{Op: "adjust", ID: "Y", Ref: "X", Actor: "O", Amount: 20},
		cmd{Op: "packet", ID: "Z", Ref: "N", Day: 1, Amount: 4}, cmd{Op: "window", ID: "W", Ref: "M", Day: 1, Units: 1},
		cmd{Op: "propose", ID: "W", Actor: "O"}, cmd{Op: "seal", ID: "W", Actor: "I"}, cmd{Op: "isolate", ID: "M"})
	before := payload()
	if bytes.Count(before, []byte(`"Scalar":`)) != 3 || bytes.Contains(before, []byte(`"Directional":`)) {
		t.Fatalf("legacy: %s", before)
	}
	upgrade := cmd{Op: "upgrade", ID: "M", Actor: "O"}
	run(74, upgrade)
	if !bytes.Equal(before, payload()) {
		t.Fatal("interrupted upgrade persisted")
	}
	run(0, upgrade)
	after := payload()
	if bytes.Count(after, []byte(`"Scalar":`)) != 1 || !bytes.Contains(after, []byte(`"Scalar":4`)) || !bytes.Contains(after, []byte(`"Directional":{"Import":0,"Export":0}`)) || !bytes.Contains(after, []byte(`"Directional":{"Import":20,"Export":0}`)) {
		t.Fatalf("migration: %s", after)
	}
	got := run(0, cmd{Op: "reading", ID: "X", Version: 1}, cmd{Op: "consumption", ID: "W", Version: 1}, cmd{Op: "series", ID: "W"}, cmd{Op: "instrument", ID: "M"})
	if got[0].Rows["X"] != "M:1:0:replaced" || got[1].Rows["W"] != "U:F:1:1:20" || got[2].Rows["1"] != "20:0:valid" || got[3].Rows["M"] != "F:U:O:isolated:50:2:1" || !bytes.Equal(after, payload()) {
		t.Fatalf("mixed readers: %#v", got)
	}
	run(0, cmd{Op: "reconnect", ID: "M"}, cmd{Op: "packet", ID: "L", Ref: "M", Day: 2, Version: 1, Amount: 17})
	if !bytes.Contains(payload(), []byte(`"Directional":{"Import":17,"Export":0}`)) {
		t.Fatal("legacy packet reverted layout")
	}
}
