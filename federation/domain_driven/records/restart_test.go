package records_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"testing"

	"network/group/records"
	"network/wire"
)

// A receipt double persists just the first request. A second contact
// verifies the entire command survived loss of the first acknowledgement.
func receipt(previous []byte, c command, _ wire.Call) ([]byte, wire.Result) {
	if c.Op == "status" && previous != nil {
		return previous, wire.Result{Code: "ok", Rows: rows{c.ID: "accepted:-"}}
	}
	body, _ := json.Marshal(c)
	if previous == nil {
		return body, wire.Result{Code: "ok"}
	}
	if !bytes.Equal(previous, body) {
		return previous, wire.Result{Code: "disputed"}
	}
	return previous, wire.Result{Code: "ok"}
}

func TestRecordHost(t *testing.T) {
	if os.Getenv("RECORDS_TEST_HOST") != "1" {
		t.Skip("subprocess only")
	}
	evidence := func(previous []byte, c command, _ wire.Call) ([]byte, wire.Result) {
		switch c.Op {
		case "unit":
			return previous, wire.Result{Code: "ok", Rows: rows{"U": "C:H:9:active"}}
		case "summary":
			return previous, wire.Result{Code: "ok", Rows: rows{"N": "C:7:P:closed:1:9:1:8"}}
		case "sign":
			return previous, wire.Result{Code: "ok"}
		}
		return previous, wire.Result{Code: "unknown"}
	}
	wire.Extend(map[string]wire.Handler{
		"filing": records.Filing, "disclosure": records.Disclosure, "bureau": receipt, "charter": evidence, "payroll": evidence,
	}, func(string, string, command) bool { return false }, func(string, string, command) bool { return true }, func(string, wire.Result) bool { return false })
	wire.Run(nil, nil)
}

func TestRestartBetweenReceiptAndPending(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	run := func(exit int, commands string, expected ...string) {
		t.Helper()
		child := exec.Command(exe, "-test.run=^TestRecordHost$")
		child.Dir = dir
		child.Env = append(os.Environ(), "RECORDS_TEST_HOST=1")
		child.Stdin = bytes.NewBufferString(commands)
		output, err := child.CombinedOutput()
		if child.ProcessState == nil || child.ProcessState.ExitCode() != exit {
			t.Fatalf("host exit %v, want %d: %s", err, exit, output)
		}
		decoder := json.NewDecoder(bytes.NewReader(output))
		for _, line := range expected {
			var reply wire.Result
			if decoder.Decode(&reply) != nil || reply.Code != "ok" || reply.Rows["R"] != line {
				t.Fatalf("want %q in host replies, got %s", line, output)
			}
		}
	}
	run(72, `{"Service":"filing","Format":1,"Op":"enroll","ID":"S","Ref":"U","Actor":"O"}
{"Service":"filing","Format":1,"Op":"open","ID":"R","Ref":"S","Day":7,"Actor":"P"}
{"Service":"filing","Format":1,"Op":"include","ID":"W","Kind":"wages","Key":"N","Ref":"R"}
{"Service":"filing","Format":1,"Op":"submit","ID":"R"}
{"Service":"filing","Format":1,"Op":"sign","Actor":"O","Ref":"M","ID":"R"}
{"Service":"filing","Op":"send","ID":"R","Cut":"peer"}
`, "", "", "", "", "")
	if _, err := os.Stat(dir + "/bureau.json"); err != nil {
		t.Fatal(err)
	}
	run(74, `{"Service":"filing","Op":"filing","Version":1,"Format":1,"ID":"R"}
{"Service":"filing","Op":"send","ID":"R","Cut":"prepared"}
`, "S:7:P:-:signed")
	run(0, `{"Service":"filing","Op":"filing","ID":"R"}
{"Service":"filing","Op":"send","ID":"R"}
{"Service":"filing","Op":"poll","ID":"R"}
{"Service":"filing","Op":"modernize","ID":"S"}
{"Service":"filing","Op":"filing","Version":1,"ID":"R"}
{"Service":"filing","Op":"payload","ID":"R"}
`, "S:7:P:-:signed:1:1:-", "", "", "", "S:7:P:-:accepted", "1,S,1,7,-,1;wages,N,9,1")
}
