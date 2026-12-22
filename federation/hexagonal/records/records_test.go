package records_test

import (
	"bytes"
	"reflect"
	"testing"

	"network/group/records"
	"network/wire"
)

type command = wire.Command
type rows = map[string]string

// A history retains only the bytes returned by the previous command.
// Every expected exchange specifies the entire outbound request.
type history struct {
	t       *testing.T
	handler wire.Handler
	prior   []byte
}

func (h *history) step(c command, code string, want rows, service string, request command, reply wire.Result) {
	h.t.Helper()
	before := bytes.Clone(h.prior)
	called := false
	next, got := h.handler(h.prior, c, func(to string, sent command) wire.Result {
		if called || to != service || request != sent {
			h.t.Fatalf("%v unexpected call %s %+v", c, to, sent)
		}
		called = true
		return reply
	})
	if called != (service != "") || code != got.Code || !reflect.DeepEqual(want, got.Rows) {
		h.t.Fatalf("%+v got %+v called=%v, expected %q %+v service=%s", c, got, called, code, want, service)
	}
	if (code != "ok" || want != nil) && !bytes.Equal(before, next) {
		h.t.Fatalf("%+v changed on failure or projection", c)
	}
	h.prior = bytes.Clone(next)
}

func (h *history) do(c command, code string) {
	h.t.Helper()
	h.step(c, code, nil, "", command{}, wire.Result{})
}

func (h *history) read(c command, want rows) {
	h.t.Helper()
	h.step(c, "ok", want, "", command{}, wire.Result{})
}

func (h *history) peer(c command, service string, req command, row, code string) {
	h.t.Helper()
	reply := wire.Result{Code: "ok"}
	if row != "" {
		reply.Rows = rows{req.ID: row}
	}
	h.step(c, code, nil, service, req, reply)
}

func (h *history) retry(c command, service string, req command) {
	h.t.Helper()
	for _, fault := range []string{"offline", "lost"} {
		h.step(c, "deferred", nil, service, req, wire.Result{Code: fault})
	}
	h.peer(c, service, req, "", "ok")
}

func TestFrozenEnvelopesAndReplacements(t *testing.T) {
	h := history{t: t, handler: records.Filing}
	h.peer(command{Op: "enroll", ID: "s", Ref: "u", Actor: "boss"}, "charter", command{Op: "unit", ID: "u"}, "co:a:5:active", "ok")
	h.do(command{Op: "open", ID: "r", Ref: "s", Actor: "clerk", Day: 4}, "ok")
	h.do(command{Op: "modernize", ID: "s"}, "ok")
	h.do(command{Op: "suspend", ID: "s"}, "ok")
	h.read(command{Op: "totals", ID: "r"}, rows{})
	h.peer(command{Op: "include", ID: "i", Ref: "r", Kind: "credit", Key: "f"}, "factor", command{Op: "exposure", ID: "f"}, "0:0:40:0:7", "upgrade")
	h.peer(command{Op: "include", ID: "w", Ref: "r", Kind: "wages", Key: "x"}, "payroll", command{Op: "summary", ID: "x"}, "co:4:p:closed:2:70:20:50", "ok")
	h.peer(command{Op: "include", ID: "m", Ref: "r", Kind: "imports", Key: "y"}, "customs", command{Op: "declaration", ID: "y"}, "a:b:c:closed:1:10:5:15:3", "ok")
	h.do(command{Op: "include", ID: "z", Ref: "r", Kind: "imports", Key: "y"}, "duplicate")
	h.do(command{Op: "submit", ID: "r"}, "ok")
	const original = "1,s,1,4,-,2;imports,y,15,3;wages,x,70,20"
	h.read(command{Op: "payload", ID: "r"}, rows{"r": original})
	h.retry(command{Op: "sign", ID: "r", Actor: "boss", Ref: "g"}, "charter", command{Op: "sign", ID: "r", Actor: "boss", Ref: "g", Site: "u", Key: "filing", Kind: "report", Amount: 2})
	h.retry(command{Op: "send", ID: "r"}, "bureau", command{Op: "receive", ID: "r", Ref: "s", Amount: 1, Version: 1, SKU: original})
	h.peer(command{Op: "poll", ID: "r"}, "bureau", command{Op: "status", ID: "r"}, "pending:-", "waiting")
	h.peer(command{Op: "poll", ID: "r"}, "bureau", command{Op: "status", ID: "r"}, "accepted:-", "ok")
	h.do(command{Op: "restore", ID: "s"}, "ok")
	h.do(command{Op: "amend", ID: "b", Ref: "r", Actor: "other"}, "ok")
	h.peer(command{Op: "include", ID: "i", Ref: "b", Kind: "credit", Key: "f"}, "factor", command{Op: "exposure", ID: "f"}, "0:0:40:0:7", "ok")
	h.peer(command{Op: "include", ID: "j", Ref: "b", Kind: "clearing", Key: "p"}, "control", command{Op: "register", ID: "p"}, "4:off:2:3:1000000000000:sealed", "ok")
	h.do(command{Op: "submit", ID: "b"}, "ok")
	const replacement = "2,s,2,4,r,2;clearing,p,1000000000000,3,j;credit,f,40,7,i"
	h.peer(command{Op: "sign", ID: "b", Actor: "boss", Ref: "g"}, "charter", command{Op: "sign", ID: "b", Actor: "boss", Ref: "g", Site: "u", Key: "filing", Kind: "report", Amount: 2}, "", "ok")
	h.peer(command{Op: "send", ID: "b"}, "bureau", command{Op: "receive", ID: "b", Ref: "s", Amount: 2, Version: 2, SKU: replacement}, "", "ok")
	h.read(command{Op: "effective", ID: "s", Day: 4}, rows{"s": "r:1:1"})
	h.peer(command{Op: "poll", ID: "b"}, "bureau", command{Op: "status", ID: "b"}, "accepted:-", "ok")
	h.read(command{Op: "effective", ID: "s", Day: 4}, rows{"s": "b:2:2"})
	h.read(command{Op: "filing", ID: "r", Version: 1}, rows{"r": "s:4:clerk:-:superseded"})
	h.read(command{Op: "filing", ID: "r"}, rows{"r": "s:4:clerk:-:superseded:1:1:-"})
	h.read(command{Op: "payload", ID: "r"}, rows{"r": original})
	h.read(command{Op: "chain", ID: "r"}, rows{"r": "-:1:superseded", "b": "r:2:accepted"})
	h.read(command{Op: "delta", ID: "b"}, rows{"wages": "-70:-20", "imports": "-15:-3", "credit": "40:7", "clearing": "1000000000000:3"})
}

func TestRetentionAndTickets(t *testing.T) {
	h := history{t: t, handler: records.Disclosure}
	h.peer(command{Op: "collection", ID: "v", Site: "u", Actor: "cust", Day: 2}, "charter", command{Op: "unit", ID: "u"}, "co:a:10:active", "ok")
	h.peer(command{Op: "capture", ID: "d", Ref: "v", Key: "r"}, "filing", command{Op: "filing", ID: "r"}, "s:4:p:-:superseded:2:1:-", "ok")
	h.do(command{Op: "lock", ID: "v"}, "ok")
	fetch, payload := command{Op: "fetch", ID: "d"}, command{Op: "payload", ID: "r"}
	const body = "2,s,1,4,-,2;wages,x,40,5,i;wages,y,70,9,j"
	for _, broken := range []string{"2,s,1,4,-,0", "2,s,1,4,-,2;wages,x,40,5,i", "1,s,1,4,-,1;wages,x,40,5", "2,t,1,4,-,1;wages,x,40,5,i"} {
		h.peer(fetch, "filing", payload, broken, "corrupt")
	}
	h.peer(fetch, "filing", payload, body, "ok")
	h.read(command{Op: "document", ID: "d"}, rows{"d": "v:r:s:4:2:stored:3:0"})
	h.do(command{Op: "hold", ID: "h", Ref: "d", Actor: "legal"}, "ok")
	h.do(command{Op: "unlock", ID: "v"}, "ok")
	h.do(command{Op: "extend", ID: "d", Day: 4}, "ok")
	h.do(command{Op: "request", ID: "q", Ref: "d", Actor: "user", Kind: "summary", Day: 4, Units: 1}, "ok")
	h.do(command{Op: "request", ID: "f", Ref: "d", Actor: "other", Kind: "full", Day: 4, Units: 2}, "ok")
	h.do(command{Op: "advance", Day: 4}, "ok")
	for id, views := range map[string]int{"q": 1, "f": 2} {
		h.do(command{Op: "review", ID: id, Actor: "cust"}, "ok")
		h.retry(command{Op: "sign", ID: id, Actor: "aud", Ref: "m"}, "charter", command{Op: "sign", ID: id, Actor: "aud", Ref: "m", Site: "u", Key: "disclosure", Kind: "audit", Amount: views})
	}
	h.do(command{Op: "view", ID: "a", Ref: "q", Actor: "user"}, "ok")
	h.do(command{Op: "view", ID: "a", Ref: "q", Actor: "user"}, "duplicate")
	for i := 0; i < 2; i++ {
		h.read(command{Op: "read", ID: "a", Actor: "user"}, rows{"wages": "2:110:14"})
	}
	h.read(command{Op: "access", ID: "q"}, rows{"q": "d:user:summary:4:1:1:spent"})
	h.do(command{Op: "view", ID: "b", Ref: "f", Actor: "other"}, "ok")
	h.read(command{Op: "read", ID: "b", Actor: "other"}, rows{"b": body})
	nominate := command{Op: "nominate", ID: "d", Actor: "cust"}
	h.do(nominate, "early")
	h.do(command{Op: "advance", Day: 5}, "ok")
	h.do(nominate, "held")
	h.do(command{Op: "release", ID: "h", Actor: "legal"}, "ok")
	h.do(nominate, "pending")
	h.do(command{Op: "expire", ID: "f"}, "ok")
	h.do(nominate, "ok")
	h.read(command{Op: "inventory", ID: "v"}, rows{"v": "u:cust:2:open:1:0"})
	h.do(command{Op: "rescue", ID: "d", Actor: "legal"}, "ok")
	h.do(nominate, "ok")
	h.do(command{Op: "erase", ID: "d", Actor: "cust"}, "separation")
	if !bytes.Contains(h.prior, []byte(body)) {
		t.Fatal("payload missing before erase")
	}
	h.do(command{Op: "erase", ID: "d", Actor: "legal"}, "ok")
	if bytes.Contains(h.prior, []byte(body)) {
		t.Fatal("payload retained after erase")
	}
	h.read(command{Op: "inventory", ID: "v"}, rows{"v": "u:cust:2:open:0:1"})
	h.read(command{Op: "audit", ID: "d"}, rows{"a": "q:user:summary:4", "b": "f:other:full:4"})
	h.do(command{Op: "read", ID: "a", Actor: "user"}, "expired")
	h.do(command{Op: "capture", ID: "e", Ref: "v", Key: "r"}, "duplicate")
}

func TestCorruptOrMisroutedSnapshot(t *testing.T) {
	h := history{t: t, handler: records.Disclosure}
	h.do(command{Op: "advance", Day: 2}, "ok")
	h.handler = records.Filing
	h.do(command{Op: "sender", ID: "s"}, "corrupt")
	h.handler = records.Disclosure
	h.prior[len(h.prior)-1] ^= 1
	h.do(command{Op: "advance", Day: 3}, "corrupt")
}
