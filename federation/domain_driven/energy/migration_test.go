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

// Exercise the actual wire envelope in a disposable subprocess. The only
// remote projection needed is the facility used to install each device.
func TestEnergyMeterProcess(t *testing.T) {
	if os.Getenv("ENERGY_METER_PROCESS") != "1" {
		t.Skip("subprocess only")
	}
	outage := func(data []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
		return data, wire.Result{Code: "ok", Rows: rows{c.ID: facility(c.ID).row}}
	}
	wire.Extend(map[string]wire.Handler{"metering": energy.Metering, "outage": outage},
		func(string, string, wire.Command) bool { return false },
		func(from, to string, c wire.Command) bool {
			return from == "metering" && to == "outage" && c.Op == "facility"
		}, nil)
	wire.Run(nil, nil)
}

func TestInterruptedPartialMigration(t *testing.T) {
	dir := t.TempDir()
	run := func(format int, cut string, commands ...cmd) []wire.Result {
		t.Helper()
		var input bytes.Buffer
		for _, c := range commands {
			err := json.NewEncoder(&input).Encode(struct {
				wire.Command
				Service, Cut string
				Format       int
			}{c, "metering", cut, format})
			if err != nil {
				t.Fatal(err)
			}
		}
		child := exec.Command(os.Args[0], "-test.run=^TestEnergyMeterProcess$")
		child.Dir = dir
		child.Env = append(os.Environ(), "ENERGY_METER_PROCESS=1")
		child.Stdin = &input
		output, err := child.CombinedOutput()
		if cut == "prepared" && child.ProcessState != nil && child.ProcessState.ExitCode() == 74 {
			return nil
		}
		if err != nil || cut != "" {
			t.Fatalf("interruption %q: %v %s", cut, err, output)
		}
		replies := make([]wire.Result, len(commands))
		decoder := json.NewDecoder(bytes.NewReader(output))
		for i := range replies {
			if err := decoder.Decode(&replies[i]); err != nil || replies[i].Code != "ok" {
				t.Fatalf("command %+v: %v %s", commands[i], err, output)
			}
		}
		return replies
	}
	payload := func() []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "metering.json"))
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct{ Payload []byte }
		if err = json.Unmarshal(data, &envelope); err != nil {
			t.Fatal(err)
		}
		return envelope.Payload
	}
	run(1, "",
		cmd{Op: "install", ID: "M", Ref: "F", Actor: "O", Amount: 10},
		cmd{Op: "install", ID: "N", Ref: "G", Actor: "O", Amount: 10},
		cmd{Op: "packet", ID: "P", Ref: "M", Day: 1, Amount: 5},
		cmd{Op: "adjust", ID: "A", Ref: "P", Actor: "O", Amount: 7},
		cmd{Op: "packet", ID: "Q", Ref: "N", Day: 1, Amount: 3},
		cmd{Op: "window", ID: "W", Ref: "M", Day: 1, Units: 1},
		cmd{Op: "propose", ID: "W", Actor: "O"},
		cmd{Op: "seal", ID: "W", Actor: "S"},
		cmd{Op: "isolate", ID: "M"})
	queries := []cmd{
		{Op: "reading", ID: "P", Version: 1}, {Op: "consumption", ID: "W", Version: 1},
		{Op: "series", ID: "W"}, {Op: "trace", ID: "A"}, {Op: "consumption", ID: "W"},
	}
	want := []rows{{"P": "M:1:5:replaced"}, {"W": "Unit:F:1:1:7"}, {"1": "7:0:valid"},
		{"P": "-:replaced", "A": "P:valid"}, {"W": "Unit:F:1:1:7:0:7:0"}}
	verify := func() {
		t.Helper()
		for i, reply := range run(1, "", queries...) {
			if !maps.Equal(reply.Rows, want[i]) {
				t.Fatalf("%v want %v", reply.Rows, want[i])
			}
		}
	}
	verify()
	before := payload()
	if bytes.Count(before, []byte(`"Scalar":`)) != 3 || bytes.Contains(before, []byte(`"Directional":`)) {
		t.Fatalf("expected three scalar records: %s", before)
	}
	upgrade := cmd{Op: "upgrade", ID: "M", Actor: "O"}
	run(2, "prepared", upgrade)
	verify()
	if !bytes.Equal(before, payload()) {
		t.Fatal("interrupted stage became visible")
	}
	run(2, "", upgrade)
	after := payload()
	if bytes.Count(after, []byte(`"Scalar":`)) != 1 || !bytes.Contains(after, []byte(`"Scalar":3`)) ||
		!bytes.Contains(after, []byte(`"Directional":{"Import":5,"Export":0}`)) ||
		!bytes.Contains(after, []byte(`"Directional":{"Import":7,"Export":0}`)) {
		t.Fatalf("partial migration failed: %s", after)
	}
	verify()
	if !bytes.Equal(after, payload()) {
		t.Fatal("legacy projections altered migrated storage")
	}
}
