package workforce_test

import (
	"bytes"
	"maps"
	"testing"

	"network/group/workforce"
	"network/wire"
)

type command = wire.Command
type rows = map[string]string

type history struct {
	t       *testing.T
	handler wire.Handler
	data    []byte
	peer    wire.Call
}

func (h *history) expect(c command, code string, want rows) {
	h.t.Helper()
	before := bytes.Clone(h.data)
	called := false
	next, r := h.handler(h.data, c, func(service string, request command) wire.Result {
		if called || h.peer == nil {
			h.t.Fatalf("unexpected peer request %s %+v", service, request)
		}
		called = true
		return h.peer(service, request)
	})
	if r.Code != code || (r.Rows == nil) != (want == nil) || !maps.Equal(r.Rows, want) {
		h.t.Fatalf("%+v returned %+v, want %s %v", c, r, code, want)
	}
	if (code != "ok" || want != nil) && !bytes.Equal(before, next) {
		h.t.Fatalf("%+v changed snapshot", c)
	}
	h.data = next
}

func (h *history) commit(commands ...command) {
	h.t.Helper()
	for _, c := range commands {
		h.expect(c, "ok", nil)
	}
}

func (h *history) response(service string, req command, r wire.Result) {
	h.t.Helper()
	h.peer = func(actual string, c command) wire.Result {
		if actual != service || c != req {
			h.t.Fatalf("got %s %+v, want %s %+v", actual, c, service, req)
		}
		h.peer = nil
		return r
	}
}

func staffed(t *testing.T) *history {
	h := &history{t: t, handler: workforce.Roster}
	h.response("charter", command{Op: "unit", ID: "U"}, wire.Result{Code: "ok", Rows: rows{"U": "C:S:100:active"}})
	h.commit(command{Op: "office", ID: "O", Ref: "U", Actor: "D", Amount: 1},
		command{Op: "person", ID: "W", Ref: "O", Actor: "I", Amount: 101, Units: 1},
		command{Op: "skill", ID: "X", Ref: "W", Kind: "desk", Day: 7})
	return h
}

func TestAttendanceRetryAndWeeklyPayroll(t *testing.T) {
	h := staffed(t)
	h.commit(command{Op: "holiday", ID: "O", Day: 8},
		command{Op: "shift", ID: "A", Ref: "O", Kind: "desk", Day: 167, Units: 5},
		command{Op: "offer", ID: "A", Ref: "W"})
	publish := command{Op: "publish", ID: "A", Actor: "D"}
	h.expect(publish, "credential", nil)
	h.commit(command{Op: "skill", ID: "Y", Ref: "W", Kind: "desk", Day: 8}, publish,
		command{Op: "revise", ID: "W", Amount: 500, Units: 40}, command{Op: "holiday", ID: "O", Day: 7},
		command{Op: "advance", Day: 168}, command{Op: "enter", ID: "A", Actor: "I"})
	h.expect(command{Op: "time", ID: "A"}, "ok", rows{"A": "168:0:0:0"})
	h.commit(command{Op: "advance", Day: 180}, command{Op: "exit", ID: "A", Actor: "I"})
	h.expect(command{Op: "time", ID: "A"}, "ok", rows{"A": "168:172:4:3"})
	approve := command{Op: "approve", ID: "A", Ref: "M", Actor: "D"}
	sig := command{Op: "sign", ID: "A", Ref: "M", Actor: "D", Site: "U", Key: "roster", Kind: "employ", Amount: 4}
	h.response("charter", sig, wire.Result{Code: "lost"})
	h.expect(approve, "deferred", nil)
	h.commit(command{Op: "amend", ID: "A", Actor: "I", Day: 169, Units: 3})
	changed := sig
	changed.Amount = 3
	h.response("charter", changed, wire.Result{Code: "disputed"})
	h.expect(approve, "disputed", nil)
	h.commit(command{Op: "amend", ID: "A", Actor: "I", Day: 168, Units: 4})
	h.response("charter", sig, wire.Result{Code: "ok"})
	h.commit(approve)
	h.expect(command{Op: "record", ID: "A", Version: 1}, "ok", rows{"A": "W:O:U:C:I:168:172:101:1"})
	h.expect(command{Op: "week", ID: "W", Day: 1}, "ok", rows{"A": "1:0"})
	h.expect(command{Op: "week", ID: "W", Day: 2}, "ok", rows{"A": "3:3"})

	b := &history{t: t, handler: workforce.Payroll}
	b.peer = func(service string, c command) wire.Result {
		if service != "roster" {
			t.Fatal(service)
		}
		next, r := workforce.Roster(h.data, c, nil)
		if !bytes.Equal(next, h.data) {
			t.Fatal("changed attendance evidence")
		}
		return r
	}
	b.commit(command{Op: "enroll", ID: "I", Ref: "W", Amount: 1, Tax: 5000},
		command{Op: "run", ID: "R", Ref: "C", Actor: "P", Day: 2})
	verify := command{Op: "verify", ID: "R", Ref: "I"}
	b.expect(verify, "ok", rows{"R": "0:1:0:0"})
	b.commit(command{Op: "import", ID: "N", Ref: "R", Key: "A"})
	b.expect(verify, "ok", rows{"R": "1:0:0:0"})
	b.expect(command{Op: "source", ID: "N"}, "ok", rows{"N": "R:A:I:169:172:101:1:111:included"})
	b.commit(command{Op: "calculate", ID: "R"}, command{Op: "change", ID: "I", Tax: 0})
	b.expect(command{Op: "slip", ID: "R", Ref: "I", Version: 1}, "ok", rows{"I": "3:2:3:708:354:354"})
	b.commit(command{Op: "submit", ID: "R"})
	authorize := command{Op: "authorize", ID: "R", Site: "U", Ref: "Q", Actor: "B"}
	signature := command{Op: "sign", ID: "R", Site: "U", Ref: "Q", Actor: "B", Key: "payroll", Kind: "release", Amount: 1}
	b.response("charter", signature, wire.Result{Code: "lost"})
	b.expect(authorize, "deferred", nil)
	b.response("charter", signature, wire.Result{Code: "ok"})
	b.commit(authorize, command{Op: "release", ID: "Z", Ref: "R", Key: "I", Amount: 100})
	b.expect(command{Op: "release", ID: "V", Ref: "R", Key: "I", Amount: 255}, "balance", nil)
	b.commit(command{Op: "release", ID: "V", Ref: "R", Key: "I", Amount: 254})
	confirm := command{Op: "confirm", ID: "Z", Ref: "T"}
	b.response("treasury", command{Op: "wire", ID: "T"}, wire.Result{Code: "offline"})
	b.expect(confirm, "deferred", nil)
	b.expect(command{Op: "liability", ID: "C"}, "ok", rows{"R": "2:354:354:354"})
	b.response("treasury", command{Op: "wire", ID: "T"}, wire.Result{Code: "ok", Rows: rows{"T": "F:100:1:5:M:Q:B:final"}})
	b.commit(confirm)
	b.expect(command{Op: "confirm", ID: "V", Ref: "T"}, "duplicate", nil)
	b.expect(command{Op: "close", ID: "R"}, "balance", nil)
	b.expect(command{Op: "slip", ID: "R", Ref: "I"}, "ok", rows{"I": "3:2:3:708:354:354:100:254"})
	b.response("treasury", command{Op: "wire", ID: "T2"}, wire.Result{Code: "ok", Rows: rows{"T2": "F:254:0:5:M:Q:B:final"}})
	b.commit(command{Op: "confirm", ID: "V", Ref: "T2"}, command{Op: "close", ID: "R"})
	b.expect(command{Op: "liability", ID: "C"}, "ok", rows{"R": "2:0:0:354"})
}

func TestHalfOpenCommitments(t *testing.T) {
	h := staffed(t)
	h.commit(command{Op: "request", ID: "L", Ref: "W", Day: 1, Units: 2}, command{Op: "decide", ID: "L", Actor: "D", Kind: "grant"})
	try := func(id string, start int, code string) {
		t.Helper()
		h.commit(command{Op: "shift", ID: id, Ref: "O", Kind: "desk", Day: start, Units: 2}, command{Op: "offer", ID: id, Ref: "W"})
		h.expect(command{Op: "publish", ID: id, Actor: "D"}, code, nil)
	}
	try("A", 2, "absent")
	try("B", 3, "ok")
	try("C", 4, "overlap")
	try("D", 14, "rest")
	try("E", 15, "ok")
	h.expect(command{Op: "load", ID: "O", Day: 5}, "ok", rows{})
	h.expect(command{Op: "load", ID: "O", Day: 4}, "ok", rows{"B": "W:desk:published"})
	h.commit(command{Op: "cancel", ID: "B"})
	h.expect(command{Op: "load", ID: "O", Day: 4}, "ok", rows{})
	h.expect(command{Op: "duty", ID: "B", Version: 1}, "ok", rows{"B": "O:desk:3:5:W:cancelled"})
}

func TestRejectCorruptedPayload(t *testing.T) {
	h := staffed(t)
	h.data[len(h.data)-1] ^= 1
	defer func() {
		if recover() == nil {
			t.Fatal("read corrupted data")
		}
	}()
	workforce.Roster(h.data, command{Op: "worker", ID: "W"}, nil)
}
