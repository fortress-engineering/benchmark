package projects_test

import (
	"bytes"
	"maps"
	"testing"

	"network/group/projects"
	"network/wire"
)

type history struct {
	t      *testing.T
	handle wire.Handler
	state  []byte
	call   wire.Call
}

func (h *history) expect(c wire.Command, code string, want map[string]string) {
	h.t.Helper()
	prior := bytes.Clone(h.state)
	calls := 0
	next, reply := h.handle(h.state, c, func(service string, request wire.Command) wire.Result {
		calls++
		if calls > 1 || h.call == nil {
			h.t.Fatalf("unexpected call %s %+v", service, request)
		}
		return h.call(service, request)
	})
	if reply.Code != code || (reply.Rows == nil) != (want == nil) || !maps.Equal(reply.Rows, want) {
		h.t.Fatalf("%+v returned %+v, want %s %#v", c, reply, code, want)
	}
	if (code != "ok" || want != nil) && !bytes.Equal(prior, next) {
		h.t.Fatalf("%s changed storage", c.Op)
	}
	h.state = next
}

func (h *history) apply(cmds ...wire.Command) {
	h.t.Helper()
	for _, cmd := range cmds {
		h.expect(cmd, "ok", nil)
	}
}

func (h *history) read(c wire.Command, want string) {
	h.t.Helper()
	h.expect(c, "ok", map[string]string{c.ID: want})
}

func (h *history) peer(service string, command wire.Command, reply wire.Result) {
	h.call = func(to string, c wire.Command) wire.Result {
		if to != service || c != command {
			h.t.Fatalf("got %s %+v, want %s %+v", to, c, service, command)
		}
		return reply
	}
}

func charter(t *testing.T, day int) *history {
	t.Helper()
	h := &history{t: t, handle: projects.Project}
	h.peer("charter", wire.Command{Op: "unit", ID: "U"}, wire.Result{Code: "ok", Rows: map[string]string{"U": "C:S:999:active"}})
	h.apply(wire.Command{Op: "charter", ID: "P", Actor: "M", Site: "U", Amount: 500, Day: day})
	h.call = nil
	return h
}

func TestDependencyGraph(t *testing.T) {
	h := charter(t, 5)
	h.expect(wire.Command{Op: "plan", ID: "P", Day: 1}, "ok", map[string]string{})
	for k, id := range []string{"a", "b", "c", "d"} {
		h.apply(wire.Command{Op: "task", ID: id, Ref: "P", Kind: "labor", Units: k + 1, Amount: 50})
	}
	h.apply(wire.Command{Op: "precede", ID: "b", Ref: "a"}, wire.Command{Op: "precede", ID: "c", Ref: "a"}, wire.Command{Op: "precede", ID: "d", Ref: "b"}, wire.Command{Op: "precede", ID: "d", Ref: "c"})
	h.expect(wire.Command{Op: "precede", ID: "d", Ref: "b"}, "duplicate", nil)
	h.expect(wire.Command{Op: "precede", ID: "a", Ref: "d"}, "cycle", nil)
	h.expect(wire.Command{Op: "precede", ID: "a", Ref: "a"}, "cycle", nil)
	h.expect(wire.Command{Op: "plan", ID: "P", Day: 1}, "ok", map[string]string{"a": "1:1:-2:-3", "b": "2:3:0:-2", "c": "2:4:-1:-3", "d": "5:8:2:-3"})
	h.expect(wire.Command{Op: "freeze", ID: "P", Day: 1}, "late", nil)
	h.apply(wire.Command{Op: "detach", ID: "d", Ref: "b"}, wire.Command{Op: "detach", ID: "d", Ref: "c"}, wire.Command{Op: "freeze", ID: "P", Day: 2})
	h.expect(wire.Command{Op: "baseline", ID: "P"}, "ok", map[string]string{"a": "2:2:2:0", "b": "3:4:4:1", "c": "3:5:3:0", "d": "2:5:2:0"})
}

func TestDeliveryLostApprovalAndEarlyClose(t *testing.T) {
	h := charter(t, 10)
	h.apply(wire.Command{Op: "task", ID: "T", Ref: "P", Kind: "labor", Units: 5, Amount: 105}, wire.Command{Op: "freeze", ID: "P", Day: 1})
	release := wire.Command{Op: "release", ID: "P", Actor: "A", Ref: "R"}
	sign := wire.Command{Op: "sign", ID: "P", Actor: "A", Ref: "R", Site: "U", Key: "project", Kind: "procure", Amount: 105}
	h.peer("charter", sign, wire.Result{Code: "lost"})
	h.expect(release, "deferred", nil)
	h.read(wire.Command{Op: "project", ID: "P"}, "U:C:M:500:10:scheduled:105")
	h.peer("charter", sign, wire.Result{Code: "ok"})
	h.apply(release, wire.Command{Op: "start", ID: "T", Actor: "L"})
	h.call = nil
	h.apply(wire.Command{Op: "change", ID: "V", Ref: "T", Actor: "M", Amount: 20}, wire.Command{Op: "change", ID: "X", Ref: "T", Actor: "M", Amount: 25}, wire.Command{Op: "decide", ID: "V", Actor: "A", Kind: "accept"})
	h.expect(wire.Command{Op: "decide", ID: "X", Actor: "A", Kind: "accept"}, "stale", nil)
	h.apply(wire.Command{Op: "update", ID: "T", Actor: "L", Units: 100}, wire.Command{Op: "check", ID: "T", Actor: "Q", Kind: "rework"})
	h.read(wire.Command{Op: "report", ID: "P"}, "0:62:0:62:62")
	h.peer("roster", wire.Command{Op: "record", ID: "S"}, wire.Result{Code: "ok", Rows: map[string]string{"S": "W:O:U:C:I:1:4:12:3:111"}})
	h.apply(wire.Command{Op: "post", ID: "K", Ref: "T", Key: "S"})
	h.call = nil
	h.expect(wire.Command{Op: "post", ID: "J", Ref: "T", Key: "S"}, "duplicate", nil)
	h.apply(wire.Command{Op: "update", ID: "T", Actor: "L", Units: 100}, wire.Command{Op: "check", ID: "T", Actor: "Q", Kind: "pass"})
	h.expect(wire.Command{Op: "close", ID: "P"}, "pending", nil)
	h.apply(wire.Command{Op: "decide", ID: "X", Actor: "Q", Kind: "deny"}, wire.Command{Op: "close", ID: "P"}, wire.Command{Op: "archive", ID: "P"}, wire.Command{Op: "advance", Day: 15})
	h.read(wire.Command{Op: "report", ID: "P"}, "0:125:36:125:89")
	h.read(wire.Command{Op: "certificate", ID: "P", Version: 1}, "C:U:1:1:500:36")
	h.read(wire.Command{Op: "certificate", ID: "P"}, "C:U:1:1:500:36:M")
}

func TestLatePredecessorAndCostSources(t *testing.T) {
	h := charter(t, 2)
	h.apply(wire.Command{Op: "task", ID: "T", Ref: "P", Kind: "external", Units: 1, Amount: 45}, wire.Command{Op: "task", ID: "Y", Ref: "P", Kind: "materials", Units: 1, Amount: 50}, wire.Command{Op: "precede", ID: "Y", Ref: "T"}, wire.Command{Op: "freeze", ID: "P", Day: 1})
	h.peer("charter", wire.Command{Op: "sign", ID: "P", Actor: "A", Ref: "R", Site: "U", Key: "project", Kind: "procure", Amount: 95}, wire.Result{Code: "ok"})
	h.apply(wire.Command{Op: "release", ID: "P", Actor: "A", Ref: "R"}, wire.Command{Op: "start", ID: "T", Actor: "L"}, wire.Command{Op: "advance", Day: 2})
	post := wire.Command{Op: "post", ID: "D", Ref: "T", Key: "K"}
	h.peer("treasury", wire.Command{Op: "wire", ID: "K"}, wire.Result{Code: "ok", Rows: map[string]string{"K": "F:42:3:9:M:X:A:sent"}})
	h.expect(post, "waiting", nil)
	h.peer("treasury", wire.Command{Op: "wire", ID: "K"}, wire.Result{Code: "ok", Rows: map[string]string{"K": "F:42:3:9:M:X:A:final"}})
	h.apply(post, wire.Command{Op: "update", ID: "T", Actor: "L", Units: 100}, wire.Command{Op: "check", ID: "T", Actor: "Q", Kind: "pass"})
	start := wire.Command{Op: "start", ID: "Y", Actor: "L"}
	h.expect(start, "blocked", nil)
	h.peer("plant", wire.Command{Op: "entry", ID: "K"}, wire.Result{Code: "ok", Rows: map[string]string{"K": "J:3:A:99:77:13:8"}})
	h.apply(wire.Command{Op: "advance", Day: 3}, start, wire.Command{Op: "post", ID: "N", Ref: "Y", Key: "K"})
	h.read(wire.Command{Op: "report", ID: "P"}, "95:45:66:-50:-21")
}
