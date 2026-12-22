package records_test

import (
	"bytes"
	"maps"
	"testing"

	"network/group/records"
	"network/wire"
)

type command = wire.Command
type rows = map[string]string

type session struct {
	t       *testing.T
	handler wire.Handler
	state   []byte
}

func (s *session) check(c command, code string, expected rows, call wire.Call) {
	s.t.Helper()
	before := bytes.Clone(s.state)
	next, r := s.handler(s.state, c, call)
	if r.Code != code || (r.Rows == nil) != (expected == nil) || !maps.Equal(r.Rows, expected) {
		s.t.Fatalf("%+v returned %+v, want %s %v", c, r, code, expected)
	}
	if code != "ok" || expected != nil {
		if !bytes.Equal(before, next) {
			s.t.Fatalf("%+v rewrote snapshot", c)
		}
	}
	s.state = next
}

func (s *session) local(c command, code string) {
	s.t.Helper()
	s.check(c, code, nil, nil)
}

func (s *session) read(c command, expected rows) {
	s.t.Helper()
	s.check(c, "ok", expected, nil)
}

func (s *session) peer(c command, code, service string, want command, reply string, values rows) {
	s.t.Helper()
	calls := 0
	s.check(c, code, nil, func(to string, actual command) wire.Result {
		calls++
		if to != service || actual != want {
			s.t.Fatalf("unexpected call %s %+v, want %s %+v", to, actual, service, want)
		}
		return wire.Result{Code: reply, Rows: values}
	})
	if calls != 1 {
		s.t.Fatalf("%+v made %d calls", c, calls)
	}
}

func TestSeriesReplacements(t *testing.T) {
	s := session{t: t, handler: records.Filing}
	s.peer(command{Op: "enroll", ID: "S", Ref: "U", Actor: "O"}, "ok", "charter", command{Op: "unit", ID: "U"}, "ok", rows{"U": "C:H:5:active"})
	s.local(command{Op: "open", ID: "R", Ref: "S", Day: 9, Actor: "P"}, "ok")
	s.local(command{Op: "modernize", ID: "S"}, "ok")
	s.local(command{Op: "submit", ID: "R"}, "empty")
	s.read(command{Op: "totals", ID: "R"}, rows{})
	wages := command{Op: "include", ID: "W", Ref: "R", Key: "N", Kind: "wages"}
	payroll := command{Op: "summary", ID: "N"}
	s.peer(wages, "waiting", "payroll", payroll, "ok", rows{"N": "C:8:A:open:1:25:7:1"})
	s.peer(wages, "mismatch", "payroll", payroll, "ok", rows{"N": "C:8:A:closed:1:25:7:1"})
	s.peer(wages, "upgrade", "payroll", payroll, "ok", rows{"N": "C:9:A:closed:1:1000000000:7:1"})
	s.peer(wages, "ok", "payroll", payroll, "ok", rows{"N": "C:9:A:closed:1:25:7:1"})
	wages.ID = "Other"
	s.local(wages, "duplicate")
	s.local(command{Op: "remove", ID: "W"}, "ok")
	s.peer(wages, "ok", "payroll", payroll, "ok", rows{"N": "C:9:A:closed:1:25:7:1"})
	credit := command{Op: "include", ID: "X", Ref: "R", Key: "Loan", Kind: "credit"}
	exposure := command{Op: "exposure", ID: "Loan"}
	s.peer(credit, "upgrade", "factor", exposure, "ok", rows{"Loan": "0:0:6:0:3"})
	s.peer(command{Op: "include", ID: "A", Ref: "R", Key: "E", Kind: "imports"}, "ok", "customs", command{Op: "declaration", ID: "E"}, "ok", rows{"E": "I:Site:B:closed:14:10:5:17:2"})
	send := func(id, payload string, serial, protocol, count int, decision string) {
		t.Helper()
		s.local(command{Op: "submit", ID: id}, "ok")
		s.read(command{Op: "payload", ID: id}, rows{id: payload})
		sign := command{Op: "sign", ID: id, Actor: "O", Ref: "M"}
		grant := command{Op: "sign", ID: id, Actor: "O", Ref: "M", Site: "U", Key: "filing", Kind: "report", Amount: count}
		s.peer(sign, "deferred", "charter", grant, "lost", nil)
		s.peer(sign, "ok", "charter", grant, "ok", nil)
		receive := command{Op: "receive", ID: id, Ref: "S", Version: protocol, Amount: serial, SKU: payload}
		s.peer(command{Op: "send", ID: id}, "deferred", "bureau", receive, "offline", nil)
		s.peer(command{Op: "send", ID: id}, "ok", "bureau", receive, "ok", nil)
		poll := command{Op: "poll", ID: id}
		status := command{Op: "status", ID: id}
		s.peer(poll, "waiting", "bureau", status, "ok", rows{id: "pending:-"})
		s.peer(poll, "ok", "bureau", status, "ok", rows{id: decision})
	}
	first := "1,S,1,9,-,2;imports,E,15,2;wages,N,25,7"
	send("R", first, 1, 1, 2, "accepted:-")
	amend := command{Op: "amend", ID: "Bad", Ref: "R", Actor: "P"}
	s.local(amend, "ok")
	credit.Ref = "Bad"
	s.peer(credit, "ok", "factor", exposure, "ok", rows{"Loan": "0:0:6:0:3"})
	send("Bad", "2,S,2,9,R,1;credit,Loan,6,3,X", 2, 2, 1, "rejected:late")
	s.read(command{Op: "filing", ID: "Bad"}, rows{"Bad": "S:9:P:R:rejected:2:2:late"})
	amend.ID = "New"
	s.local(amend, "duplicate")
	s.local(command{Op: "void", ID: "Bad"}, "ok")
	s.local(amend, "ok")
	s.read(command{Op: "effective", ID: "S", Day: 9}, rows{"S": "R:1:1"})
	s.peer(command{Op: "include", ID: "J", Ref: "New", Kind: "clearing", Key: "A"}, "ok", "control", command{Op: "register", ID: "A"}, "ok", rows{"A": "9:P:10:7:1500000000:sealed"})
	s.local(command{Op: "suspend", ID: "S"}, "ok")
	send("New", "2,S,3,9,R,1;clearing,A,1500000000,7,J", 3, 2, 1, "accepted:-")
	s.read(command{Op: "effective", ID: "S", Day: 9}, rows{"S": "New:3:2"})
	s.read(command{Op: "payload", ID: "R"}, rows{"R": first})
	s.read(command{Op: "filing", ID: "R", Version: 1}, rows{"R": "S:9:P:-:superseded"})
	s.read(command{Op: "chain", ID: "Bad"}, rows{"R": "-:1:superseded", "New": "R:3:accepted"})
	s.read(command{Op: "delta", ID: "New"}, rows{"imports": "-15:-2", "wages": "-25:-7", "clearing": "1500000000:7"})
	s.state[len(s.state)-1] ^= 1
	s.local(command{Op: "sender", ID: "S"}, "corrupt")
}

func TestControlledReleaseAndErasure(t *testing.T) {
	s := session{t: t, handler: records.Disclosure}
	s.peer(command{Op: "collection", ID: "V", Site: "U", Actor: "C", Day: 3}, "ok", "charter", command{Op: "unit", ID: "U"}, "ok", rows{"U": "Firm:H:80:active"})
	capture := command{Op: "capture", ID: "D", Ref: "V", Key: "F"}
	s.peer(capture, "ok", "filing", command{Op: "filing", ID: "F"}, "ok", rows{"F": "S:10:P:-:superseded:2:1:-"})
	s.local(command{Op: "lock", ID: "V"}, "ok")
	fetch := command{Op: "fetch", ID: "D"}
	payload := command{Op: "payload", ID: "F"}
	for _, bad := range []string{"", "1,S,1,10,-,1;x", "2,T,1,10,-,1;x", "2,S,1,12,-,1;x", "2,S,1,10,-,0", "2,S,1,10,-,2;x"} {
		s.peer(fetch, "corrupt", "filing", payload, "ok", rows{"F": bad})
	}
	frozen := "2,S,1,10,-,3;credit,K,3,0,I;wages,A,1000000000000,50,J;wages,B,2,1,L"
	s.peer(fetch, "ok", "filing", payload, "ok", rows{"F": frozen})
	s.local(command{Op: "extend", ID: "D", Day: 4}, "stale")
	s.local(command{Op: "extend", ID: "D", Day: 5}, "ok")
	hold := command{Op: "hold", ID: "H", Ref: "D", Actor: "Legal"}
	s.local(hold, "ok")
	request := command{Op: "request", ID: "R", Actor: "User", Ref: "D", Kind: "summary", Day: 5, Units: 1}
	s.local(request, "conflict")
	s.local(command{Op: "unlock", ID: "V"}, "ok")
	s.local(request, "ok")
	request.ID, request.Kind = "F", "full"
	s.local(request, "ok")
	request.ID = "Pending"
	s.local(request, "ok")
	s.local(command{Op: "lock", ID: "V"}, "ok")
	for _, id := range []string{"R", "F"} {
		s.local(command{Op: "review", ID: id, Actor: "C"}, "ok")
		sign := command{Op: "sign", ID: id, Actor: "Auditor", Ref: "Mandate"}
		grant := command{Op: "sign", ID: id, Actor: "Auditor", Ref: "Mandate", Kind: "audit", Key: "disclosure", Site: "U", Amount: 1}
		s.peer(sign, "deferred", "charter", grant, "lost", nil)
		s.peer(sign, "ok", "charter", grant, "ok", nil)
		view := command{Op: "view", ID: "T" + id, Ref: id, Actor: "User"}
		s.local(view, "ok")
		s.local(view, "duplicate")
	}
	read := command{Op: "read", ID: "TR", Actor: "User"}
	for i := 0; i < 2; i++ {
		s.read(read, rows{"credit": "1:3:0", "wages": "2:1000000000002:51"})
		s.read(command{Op: "read", ID: "TF", Actor: "User"}, rows{"TF": frozen})
	}
	s.read(command{Op: "access", ID: "R"}, rows{"R": "D:User:summary:5:1:1:spent"})
	nominate := command{Op: "nominate", ID: "D", Actor: "C"}
	s.local(command{Op: "advance", Day: 5}, "ok")
	s.local(nominate, "early")
	s.local(command{Op: "advance", Day: 6}, "ok")
	s.local(nominate, "held")
	s.local(command{Op: "release", ID: "H", Actor: "Legal"}, "ok")
	s.local(nominate, "pending")
	s.local(command{Op: "expire", ID: "Pending"}, "ok")
	s.local(nominate, "ok")
	s.read(command{Op: "inventory", ID: "V"}, rows{"V": "U:C:3:locked:1:0"})
	s.local(command{Op: "rescue", ID: "D", Actor: "Other"}, "ok")
	s.local(nominate, "ok")
	s.local(command{Op: "erase", ID: "D", Actor: "C"}, "separation")
	s.local(command{Op: "erase", ID: "D", Actor: "Other"}, "ok")
	if bytes.Contains(s.state, []byte(frozen)) {
		t.Fatal("erased payload survived")
	}
	s.local(read, "expired")
	s.read(command{Op: "audit", ID: "D"}, rows{"TR": "R:User:summary:1", "TF": "F:User:full:1"})
	s.read(command{Op: "document", ID: "D"}, rows{"D": "V:F:S:10:2:erased:5:0"})
	s.read(command{Op: "inventory", ID: "V"}, rows{"V": "U:C:3:locked:0:1"})
	s.local(command{Op: "unlock", ID: "V"}, "ok")
	capture.ID = "Again"
	s.local(capture, "duplicate")
}
