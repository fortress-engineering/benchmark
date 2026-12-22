package records_test

import (
	"bytes"
	"encoding/base64"
	"os"
	"os/exec"
	"reflect"
	"testing"

	"network/group/records"
	"network/wire"
)

type command = wire.Command
type projection = map[string]string

type history struct {
	t       *testing.T
	handler wire.Handler
	state   []byte
	peer    wire.Call
}

func (h *history) check(c command, code string, rows projection) {
	h.t.Helper()
	before := bytes.Clone(h.state)
	called := false
	next, reply := h.handler(h.state, c, func(name string, request command) wire.Result {
		if called || h.peer == nil {
			h.t.Fatalf("unexpected peer call %s %+v", name, request)
		}
		called = true
		return h.peer(name, request)
	})
	if reply.Code != code || !reflect.DeepEqual(reply.Rows, rows) {
		h.t.Fatalf("%+v returned %#v, want %s %#v", c, reply, code, rows)
	}
	if (code != "ok" || rows != nil) && !bytes.Equal(before, next) {
		h.t.Fatalf("%+v changed snapshot", c)
	}
	h.state = next
}

func (h *history) ok(c command) {
	h.t.Helper()
	h.check(c, "ok", nil)
}

func (h *history) read(c command, rows projection) {
	h.t.Helper()
	h.check(c, "ok", rows)
}

func response(id, fields string) wire.Result {
	return wire.Result{Code: "ok", Rows: projection{id: fields}}
}

const original = "1,S,1,7,-,2;imports,B,24,5;wages,Z,100,9"
const replacement = "2,S,2,7,R,2;clearing,J,200,2,L;credit,K,1000000000,41,C"

func TestExchange(t *testing.T) {
	// Reopen the parent's post-amendment snapshot in a fresh process.
	if encoded := os.Getenv("RECORDS_MIXED_SNAPSHOT"); encoded != "" {
		state, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		h := history{t: t, handler: records.Filing, state: state}
		h.read(command{Op: "filing", ID: "R", Version: 1}, projection{"R": "S:7:P:-:superseded"})
		h.read(command{Op: "filing", ID: "R"}, projection{"R": "S:7:P:-:superseded:1:1:-"})
		h.read(command{Op: "payload", ID: "R"}, projection{"R": original})
		h.read(command{Op: "payload", ID: "A"}, projection{"A": replacement})
		h.read(command{Op: "delta", ID: "A"}, projection{"wages": "-100:-9", "imports": "-24:-5", "clearing": "200:2", "credit": "1000000000:41"})
		return
	}

	receipts := map[string]command{}
	firstSign := true
	status := "pending:-"
	h := history{t: t, handler: records.Filing}
	h.peer = func(service string, c command) wire.Result {
		switch service + "." + c.Op {
		case "charter.unit":
			return response(c.ID, "Co:Boss:500:active")
		case "payroll.summary":
			return response(c.ID, "Co:7:U:closed:1:100:9:91")
		case "customs.declaration":
			return response(c.ID, "I:V:T:closed:8:17:7:24:5")
		case "control.register":
			return response(c.ID, "7:P:8:2:200:sealed")
		case "factor.exposure":
			return response(c.ID, "0:0:1000000000:7:41")
		case "charter.sign":
			want := command{Op: "sign", ID: c.ID, Ref: "M", Actor: "O", Site: "U", Key: "filing", Kind: "report", Amount: 2}
			if c != want {
				t.Fatalf("signature %+v", c)
			}
			if firstSign {
				firstSign = false
				return wire.Result{Code: "lost"}
			}
			return wire.Result{Code: "ok"}
		case "bureau.receive":
			if first, found := receipts[c.ID]; found {
				if first != c {
					t.Fatal("retry changed receipt")
				}
				return wire.Result{Code: "ok"}
			}
			receipts[c.ID] = c
			return wire.Result{Code: "lost"}
		case "bureau.status":
			return response(c.ID, status)
		default:
			t.Fatalf("unexpected %s %+v", service, c)
			return wire.Result{}
		}
	}
	h.ok(command{Op: "enroll", ID: "S", Ref: "U", Actor: "O"})
	h.ok(command{Op: "open", ID: "R", Ref: "S", Day: 7, Actor: "P"})
	h.ok(command{Op: "modernize", ID: "S"})
	h.check(command{Op: "include", ID: "C", Ref: "R", Kind: "credit", Key: "K"}, "upgrade", nil)
	h.ok(command{Op: "include", ID: "W", Ref: "R", Kind: "wages", Key: "Z"})
	h.ok(command{Op: "include", ID: "I", Ref: "R", Kind: "imports", Key: "B"})
	h.ok(command{Op: "submit", ID: "R"})
	sign := command{Op: "sign", ID: "R", Ref: "M", Actor: "O"}
	h.check(sign, "deferred", nil)
	h.ok(sign)
	send := command{Op: "send", ID: "R"}
	h.check(send, "deferred", nil)
	h.ok(send)
	if receipts["R"] != (command{Op: "receive", ID: "R", Ref: "S", Version: 1, Amount: 1, SKU: original}) {
		t.Fatal(receipts)
	}
	h.check(command{Op: "poll", ID: "R"}, "waiting", nil)
	status = "accepted:-"
	h.ok(command{Op: "poll", ID: "R"})
	h.ok(command{Op: "amend", ID: "A", Ref: "R", Actor: "Q"})
	h.ok(command{Op: "include", ID: "C", Ref: "A", Kind: "credit", Key: "K"})
	h.ok(command{Op: "include", ID: "L", Ref: "A", Kind: "clearing", Key: "J"})
	h.ok(command{Op: "submit", ID: "A"})
	h.ok(command{Op: "sign", ID: "A", Actor: "O", Ref: "M"})
	h.check(command{Op: "send", ID: "A"}, "deferred", nil)
	h.ok(command{Op: "send", ID: "A"})
	h.read(command{Op: "effective", ID: "S", Day: 7}, projection{"S": "R:1:1"})
	h.ok(command{Op: "poll", ID: "A"})
	h.read(command{Op: "effective", ID: "S", Day: 7}, projection{"S": "A:2:2"})
	child := exec.Command(os.Args[0], "-test.run=^TestExchange$")
	child.Env = append(os.Environ(), "RECORDS_MIXED_SNAPSHOT="+base64.StdEncoding.EncodeToString(h.state))
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
}

func TestRetention(t *testing.T) {
	h := history{t: t, handler: records.Disclosure}
	payload := "2,S,2,7,R,1"
	signCalls := 0
	h.peer = func(service string, c command) wire.Result {
		switch service + "." + c.Op {
		case "charter.unit":
			return response(c.ID, "Co:B:10:active")
		case "filing.filing":
			return response(c.ID, "S:7:Q:R:accepted:2:2:-")
		case "filing.payload":
			return response(c.ID, payload)
		case "charter.sign":
			if c != (command{Op: "sign", ID: "X", Actor: "O", Ref: "M", Site: "U", Kind: "audit", Key: "disclosure", Amount: 1}) {
				t.Fatal(c)
			}
			signCalls++
			if signCalls == 1 {
				return wire.Result{Code: "offline"}
			}
			return wire.Result{Code: "ok"}
		default:
			t.Fatalf("unexpected %s %+v", service, c)
			return wire.Result{}
		}
	}
	h.ok(command{Op: "collection", ID: "V", Site: "U", Actor: "C", Day: 2})
	h.ok(command{Op: "capture", ID: "D", Ref: "V", Key: "A"})
	h.ok(command{Op: "lock", ID: "V"})
	h.check(command{Op: "fetch", ID: "D"}, "corrupt", nil)
	payload = replacement
	h.ok(command{Op: "fetch", ID: "D"})
	h.read(command{Op: "document", ID: "D"}, projection{"D": "V:A:S:7:2:stored:3:0"})
	request := command{Op: "request", ID: "X", Ref: "D", Actor: "R", Kind: "summary", Day: 3, Units: 1}
	h.check(request, "conflict", nil)
	h.ok(command{Op: "unlock", ID: "V"})
	h.ok(request)
	h.ok(command{Op: "review", ID: "X", Actor: "C"})
	sign := command{Op: "sign", ID: "X", Actor: "O", Ref: "M"}
	h.check(sign, "deferred", nil)
	h.ok(sign)
	h.peer = nil
	h.ok(command{Op: "advance", Day: 3})
	h.ok(command{Op: "view", ID: "T", Ref: "X", Actor: "R"})
	read := command{Op: "read", ID: "T", Actor: "R"}
	for range 2 {
		h.read(read, projection{"clearing": "1:200:2", "credit": "1:1000000000:41"})
	}
	h.read(command{Op: "access", ID: "X"}, projection{"X": "D:R:summary:3:1:1:spent"})
	h.ok(command{Op: "hold", ID: "H", Ref: "D", Actor: "L"})
	h.ok(command{Op: "request", ID: "Y", Ref: "D", Actor: "R", Kind: "full", Day: 3, Units: 1})
	nominate := command{Op: "nominate", ID: "D", Actor: "C"}
	h.check(nominate, "early", nil)
	h.ok(command{Op: "advance", Day: 4})
	h.check(read, "expired", nil)
	h.check(nominate, "held", nil)
	h.ok(command{Op: "release", ID: "H", Actor: "L"})
	h.check(nominate, "pending", nil)
	h.ok(command{Op: "expire", ID: "Y"})
	h.ok(nominate)
	h.read(command{Op: "inventory", ID: "V"}, projection{"V": "U:C:2:open:1:0"})
	h.ok(command{Op: "rescue", ID: "D", Actor: "L"})
	h.ok(nominate)
	h.check(command{Op: "erase", ID: "D", Actor: "C"}, "separation", nil)
	h.ok(command{Op: "erase", ID: "D", Actor: "L"})
	if bytes.Contains(h.state, []byte(replacement)) {
		t.Fatal("payload survived erasure")
	}
	h.read(command{Op: "inventory", ID: "V"}, projection{"V": "U:C:2:open:0:1"})
	h.read(command{Op: "audit", ID: "D"}, projection{"T": "X:R:summary:3"})
	h.check(command{Op: "capture", ID: "F", Ref: "V", Key: "A"}, "duplicate", nil)
	h.state[len(h.state)-2] ^= 1
	h.check(command{Op: "document", ID: "D"}, "corrupt", nil)
}
