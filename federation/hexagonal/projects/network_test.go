package projects_test

import (
	"bytes"
	"maps"
	"testing"

	"network/group/projects"
	"network/wire"
)

type cmd = wire.Command

// Keep only the bytes a host would commit. Expect a single peer request
// when specified, and byte-for-byte preservation on reads and failures.
type history struct {
	handler  wire.Handler
	previous []byte
}

func (h *history) step(t *testing.T, c cmd, code string, rows map[string]string, peer wire.Call) {
	t.Helper()
	calls := 0
	before := bytes.Clone(h.previous)
	next, got := h.handler(h.previous, c, func(service string, request cmd) wire.Result {
		calls++
		if peer == nil || calls > 1 {
			t.Fatalf("unexpected %s %+v", service, request)
		}
		return peer(service, request)
	})
	if peer != nil && calls != 1 {
		t.Fatalf("no call for %+v", c)
	}
	if got.Code != code || (rows == nil) != (got.Rows == nil) || !maps.Equal(rows, got.Rows) {
		t.Fatalf("%+v returned %+v, want %s %v", c, got, code, rows)
	}
	if (rows != nil || code != "ok") && !bytes.Equal(next, before) {
		t.Fatalf("%+v changed state", c)
	}
	h.previous = next
}

func (h *history) apply(t *testing.T, c cmd) {
	t.Helper()
	h.step(t, c, "ok", nil, nil)
}

func (h *history) read(t *testing.T, c cmd, value string) {
	t.Helper()
	h.step(t, c, "ok", map[string]string{c.ID: value}, nil)
}

func expect(t *testing.T, service string, request cmd, code, value string) wire.Call {
	return func(to string, c cmd) wire.Result {
		t.Helper()
		if to != service || c != request {
			t.Fatalf("got %s %+v, want %s %+v", to, c, service, request)
		}
		r := wire.Result{Code: code}
		if value != "" {
			r.Rows = map[string]string{request.ID: value}
		}
		return r
	}
}

func TestSignatureRetryAndArchivedHandoff(t *testing.T) {
	p := history{handler: projects.Project}
	p.step(t, cmd{Op: "charter", ID: "P", Site: "U", Actor: "M", Amount: 90, Day: 5}, "ok", nil,
		expect(t, "charter", cmd{Op: "unit", ID: "U"}, "ok", "C:S:100:active"))
	p.step(t, cmd{Op: "plan", ID: "P", Day: 1}, "ok", map[string]string{}, nil)
	p.apply(t, cmd{Op: "task", ID: "T", Ref: "P", Kind: "labor", Amount: 50, Units: 3})
	p.apply(t, cmd{Op: "freeze", ID: "P", Day: 1})
	release := cmd{Op: "release", ID: "P", Actor: "Q", Ref: "R"}
	sig := cmd{Op: "sign", ID: "P", Ref: "R", Actor: "Q", Key: "project", Site: "U", Kind: "procure", Amount: 50}
	p.step(t, release, "deferred", nil, expect(t, "charter", sig, "lost", ""))
	p.read(t, cmd{Op: "project", ID: "P"}, "U:C:M:90:5:scheduled:50")
	p.step(t, release, "ok", nil, expect(t, "charter", sig, "ok", ""))
	p.apply(t, cmd{Op: "start", ID: "T", Actor: "L"})
	post := cmd{Op: "post", ID: "X", Ref: "T", Key: "Z"}
	p.step(t, post, "deferred", nil, expect(t, "roster", cmd{Op: "record", ID: "Z"}, "offline", ""))
	p.step(t, post, "ok", nil, expect(t, "roster", cmd{Op: "record", ID: "Z"}, "ok", "W:O:U:C:I:1:3:20:2:11"))
	p.step(t, cmd{Op: "post", ID: "Y", Ref: "T", Key: "Z"}, "duplicate", nil, nil)
	p.apply(t, cmd{Op: "update", ID: "T", Actor: "L", Units: 100})
	p.apply(t, cmd{Op: "check", ID: "T", Actor: "Q", Kind: "pass"})
	p.apply(t, cmd{Op: "close", ID: "P"})
	p.apply(t, cmd{Op: "archive", ID: "P"})
	p.apply(t, cmd{Op: "advance", Day: 20})
	p.read(t, cmd{Op: "report", ID: "P"}, "0:50:40:50:10")
	p.read(t, cmd{Op: "certificate", ID: "P", Version: 1}, "C:U:1:1:90:40")

	a := history{handler: projects.Assets}
	a.step(t, cmd{Op: "acquire", ID: "A", Ref: "P", Actor: "O"}, "ok", nil, func(to string, c cmd) wire.Result {
		if to != "project" || c != (cmd{Op: "certificate", ID: "P"}) {
			t.Fatal(to, c)
		}
		_, r := projects.Project(p.previous, c, nil)
		return r
	})
	a.apply(t, cmd{Op: "component", ID: "B", Ref: "A", Amount: 40, Tax: 1, Units: 2})
	activate := cmd{Op: "activate", ID: "A", Actor: "Q", Key: "R"}
	sig.ID, sig.Key, sig.Amount = "A", "assets", 40
	a.step(t, activate, "deferred", nil, expect(t, "charter", sig, "lost", ""))
	a.read(t, cmd{Op: "part", ID: "B", Version: 1}, "A:40:1:2:staged:0:0")
	a.apply(t, cmd{Op: "close", ID: "Jan"})
	a.step(t, activate, "ok", nil, expect(t, "charter", sig, "ok", ""))
	a.read(t, cmd{Op: "register", ID: "A"}, "P:C:U:40:O:active:2")
	a.apply(t, cmd{Op: "charge", ID: "B"})
	a.read(t, cmd{Op: "part", ID: "B"}, "A:40:1:2:service:21:1:19:0")
	a.step(t, cmd{Op: "schedule", ID: "B"}, "ok", map[string]string{"3": "20"}, nil)
}

func TestDamagedSnapshotFailsClosed(t *testing.T) {
	snapshot, _ := projects.Assets(nil, cmd{Op: "close", ID: "s"}, nil)
	snapshot[len(snapshot)-2] ^= 1
	defer func() {
		if recover() == nil {
			t.Fatal("accepted damaged snapshot")
		}
	}()
	projects.Assets(snapshot, cmd{Op: "current"}, nil)
}
