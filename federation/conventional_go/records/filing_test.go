package records_test

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"testing"

	"network/group/records"
)

const original = "1,S,1,7,-,2;imports,Z,15,1;wages,W,100,20"
const replacement = "2,S,2,7,F,3;clearing,K,80,2,L;credit,A,1000000000000,4,Q;credit,Z,12,0,R"

func TestMixedProtocolsAndReplacement(t *testing.T) {
	h := history{t: t, handle: records.Filing}
	h.unit()
	h.ok(command{Op: "enroll", ID: "S", Ref: "U", Actor: "Officer"})
	h.ok(command{Op: "open", ID: "F", Ref: "S", Day: 7, Actor: "P"})
	h.ok(command{Op: "modernize", ID: "S"})
	h.ok(command{Op: "suspend", ID: "S"})
	h.step(command{Op: "open", ID: "G", Ref: "S", Day: 9, Actor: "P"}, "conflict", nil)
	h.expect("factor", command{Op: "exposure", ID: "A"}, "ok", "0:0:20:0:0")
	h.step(command{Op: "include", ID: "Q", Ref: "F", Kind: "credit", Key: "A"}, "upgrade", nil)
	h.expect("payroll", command{Op: "summary", ID: "W"}, "ok", "C:7:A:closed:1:100:20:80")
	h.ok(command{Op: "include", ID: "I", Ref: "F", Kind: "wages", Key: "W"})
	h.step(command{Op: "include", ID: "J", Ref: "F", Kind: "wages", Key: "W"}, "duplicate", nil)
	h.expect("customs", command{Op: "declaration", ID: "Z"}, "ok", "Importer:X:Y:closed:4:10:5:15:1")
	h.ok(command{Op: "include", ID: "J", Ref: "F", Kind: "imports", Key: "Z"})
	h.ok(command{Op: "submit", ID: "F"})
	h.read(command{Op: "payload", ID: "F"}, original)
	h.exchange("F", 1, 1, 2, original)
	h.ok(command{Op: "restore", ID: "S"})
	h.ok(command{Op: "amend", ID: "G", Ref: "F", Actor: "P"})
	h.step(command{Op: "amend", ID: "H", Ref: "F", Actor: "P"}, "duplicate", nil)
	h.expect("factor", command{Op: "exposure", ID: "Z"}, "ok", "0:0:12:2:0")
	h.ok(command{Op: "include", ID: "R", Ref: "G", Kind: "credit", Key: "Z"})
	h.expect("factor", command{Op: "exposure", ID: "A"}, "ok", "0:0:1000000000000:0:4")
	h.ok(command{Op: "include", ID: "Q", Ref: "G", Kind: "credit", Key: "A"})
	h.expect("control", command{Op: "register", ID: "K"}, "ok", "7:X:5:2:80:sealed")
	h.ok(command{Op: "include", ID: "L", Ref: "G", Kind: "clearing", Key: "K"})
	h.ok(command{Op: "submit", ID: "G"})
	h.read(command{Op: "effective", ID: "S", Day: 7}, "F:1:1")
	h.exchange("G", 2, 2, 3, replacement)
	h.read(command{Op: "effective", ID: "S", Day: 7}, "G:2:2")
	h.step(command{Op: "delta", ID: "G"}, "ok", map[string]string{
		"wages": "-100:-20", "imports": "-15:-1", "clearing": "80:2", "credit": "1000000000012:4",
	})
	h.read(command{Op: "payload", ID: "F"}, original)
	h.read(command{Op: "filing", ID: "F", Version: 1}, "S:7:P:-:superseded")
	h.read(command{Op: "filing", ID: "G"}, "S:7:P:F:accepted:2:2:-")
}

func (h *history) exchange(id string, serial, protocol, count int, payload string) {
	h.t.Helper()
	sign := command{Op: "sign", ID: id, Actor: "Officer", Ref: "Mandate", Site: "U", Key: "filing", Kind: "report", Amount: count}
	h.expect("charter", sign, "ok", "")
	h.ok(command{Op: "sign", ID: id, Actor: "Officer", Ref: "Mandate"})
	send := command{Op: "send", ID: id}
	receipt := command{Op: "receive", ID: id, Ref: "S", Amount: serial, Version: protocol, SKU: payload}
	h.expect("bureau", receipt, "lost", "")
	h.step(send, "deferred", nil)
	if protocol == 2 {
		cmd := exec.Command(os.Args[0], "-test.run=^TestResumeSigned$")
		cmd.Env = append(os.Environ(), "RECORDS_RESUME=1")
		cmd.Stdin = bytes.NewReader(h.state)
		if out, err := cmd.CombinedOutput(); err != nil {
			h.t.Fatalf("restart: %v %s", err, out)
		}
	}
	h.expect("bureau", receipt, "ok", "")
	h.ok(send)
	h.expect("bureau", command{Op: "status", ID: id}, "ok", "pending:-")
	h.step(command{Op: "poll", ID: id}, "waiting", nil)
	h.expect("bureau", command{Op: "status", ID: id}, "ok", "accepted:-")
	h.ok(command{Op: "poll", ID: id})
}

// A fresh process can still project both return versions and replay the
// exact transmission from the snapshot that survived the lost reply.
func TestResumeSigned(t *testing.T) {
	if os.Getenv("RECORDS_RESUME") != "1" {
		t.Skip("invoked by mixed-protocol test")
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	h := history{t: t, handle: records.Filing, state: data}
	h.read(command{Op: "filing", ID: "F", Version: 1}, "S:7:P:-:accepted")
	h.read(command{Op: "filing", ID: "G"}, "S:7:P:F:signed:2:2:-")
	h.read(command{Op: "payload", ID: "F"}, original)
	h.expect("bureau", command{Op: "receive", ID: "G", Ref: "S", Amount: 2, Version: 2, SKU: replacement}, "ok", "")
	h.ok(command{Op: "send", ID: "G"})
}
