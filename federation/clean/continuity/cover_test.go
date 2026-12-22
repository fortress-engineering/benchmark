package continuity_test

import (
	"testing"

	"network/group/continuity"
	"network/wire"
)

// A committed signature survives a dropped reply. The peer only acknowledges
// a replay with exactly the same terms.
type peers struct {
	t          *testing.T
	signatures map[string]command
	drop       bool
	finding    string
}

func (p *peers) call(service string, c command) wire.Result {
	if c.Op != "sign" && c != (command{Op: c.Op, ID: c.ID}) {
		p.t.Fatalf("extra projection fields %+v", c)
	}
	switch service + "." + c.Op {
	case "charter.unit":
		return projection(c.ID, "C:S:5000:active")
	case "charter.sign":
		if prior, seen := p.signatures[c.ID]; seen && prior != c {
			return wire.Result{Code: "disputed"}
		}
		p.signatures[c.ID] = c
		if p.drop {
			p.drop = false
			return wire.Result{Code: "lost"}
		}
		return wire.Result{Code: "ok"}
	case "outage.finding":
		return projection(c.ID, p.finding)
	case "treasury.wire":
		if c.ID == "pending" {
			return projection(c.ID, "F:500:0:15:M:T:A:posted")
		}
		return projection(c.ID, "F:"+c.ID+":4:15:M:T:A:final")
	}
	p.t.Fatalf("unexpected call %s %+v", service, c)
	return wire.Result{}
}

func quoted(t *testing.T) (*history, *peers) {
	t.Helper()
	p := &peers{t: t, signatures: map[string]command{}, finding: "asset:U:1:24:0:15:200"}
	h := &history{t: t, handler: continuity.Cover, call: p.call}
	h.ok(command{Op: "quote", ID: "P", Site: "U", Actor: "issuer", Amount: 100, Tax: 5000, Units: 10})
	return h, p
}

func bind() command { return command{Op: "bind", ID: "P", Actor: "buyer", Ref: "grant", Day: 1} }
func notify(id string) command {
	return command{Op: "notify", ID: id, Key: "event" + id, Actor: "owner", Ref: "P"}
}
func adjust(id string, allowed int) command {
	return command{Op: "adjust", ID: id, Amount: allowed, Actor: "adjuster"}
}
func respond(id, decision string) command {
	return command{Op: "respond", ID: id, Actor: "owner", Kind: decision}
}
func arbitrate(id, decision string) command {
	return command{Op: "arbitrate", ID: id, Actor: "judge", Kind: decision}
}
func authorize(id string) command {
	return command{Op: "authorize", ID: id, Actor: "approver", Ref: "mandate"}
}
func apply(id, ref string) command { return command{Op: "apply", ID: id, Ref: ref} }

func TestLostSignaturesAndPartialRemittance(t *testing.T) {
	h, p := quoted(t)
	p.drop = true
	h.reject(bind(), "deferred")
	h.read("policy", "P", "U:issuer:100:5000:10:quoted:0:0")
	if got := p.signatures["P"]; got != (command{Op: "sign", ID: "P", Actor: "buyer", Ref: "grant", Site: "U", Key: "cover", Kind: "procure", Amount: 100}) {
		t.Fatalf("incorrect policy signature %+v", got)
	}
	altered := bind()
	altered.Ref = "different"
	h.reject(altered, "disputed")
	h.ok(bind(), notify("A"), adjust("A", 95), respond("A", "agree"))
	p.drop = true
	h.reject(authorize("A"), "deferred")
	h.read("claim", "A", "P:eventA:owner:agreed:adjuster:50:0:1")
	if got := p.signatures["p/A"]; got != (command{Op: "sign", ID: "p/A", Actor: "approver", Ref: "mandate", Site: "U", Key: "cover", Kind: "receive", Amount: 50}) {
		t.Fatalf("incorrect claim signature %+v", got)
	}
	h.ok(authorize("A"))
	h.reject(apply("A", "pending"), "waiting")
	h.reject(apply("A", "51"), "excess")
	h.ok(apply("A", "20"))
	h.read("claim", "A", "P:eventA:owner:partial:adjuster:30:20:1")
	h.read("exposure", "P", "30:20:50")
	h.reject(apply("A", "20"), "duplicate")
	h.ok(apply("A", "30"), notify("B"), adjust("B", 200), respond("B", "agree"), authorize("B"))
	h.reject(apply("B", "30"), "duplicate")
	h.read("exposure", "P", "50:50:0")
	h.step(command{Op: "payments", ID: "A"}, "ok", map[string]string{"20": "20", "30": "30"})
}

func TestReserveCapArbitrationHistoryAndClosing(t *testing.T) {
	h, _ := quoted(t)
	h.ok(bind(), notify("A"), adjust("A", 96), respond("A", "object"), notify("B"), adjust("B", 200))
	h.read("exposure", "P", "100:0:0")
	h.read("claim", "B", "P:eventB:owner:assessed:adjuster:49:0:1")
	h.reject(command{Op: "arbitrate", ID: "A", Actor: "adjuster", Kind: "deny"}, "separation")
	h.ok(arbitrate("A", "revise"))
	h.read("claim", "A", "P:eventA:owner:reopened:adjuster:0:0:1")
	h.read("exposure", "P", "49:0:51")
	h.ok(command{Op: "adjust", ID: "A", Actor: "second", Amount: 200}, respond("A", "object"), arbitrate("A", "uphold"))
	h.step(command{Op: "history", ID: "A"}, "ok", map[string]string{"1": "adjuster:96:51:51", "2": "second:200:103:51"})
	h.ok(notify("C"), adjust("C", 100), respond("C", "agree"))
	h.reject(authorize("C"), "empty")
	h.ok(command{Op: "clear", ID: "C"}, respond("B", "object"), arbitrate("B", "deny"))
	h.step(command{Op: "history", ID: "B"}, "ok", map[string]string{"1": "adjuster:200:103:49"})
	h.ok(command{Op: "advance", Day: 31}, command{Op: "lapse", ID: "P"}, notify("D"), adjust("D", 150),
		command{Op: "withdraw", ID: "D", Actor: "owner"})
	h.reject(command{Op: "close", ID: "P"}, "early")
	h.ok(command{Op: "advance", Day: 32})
	h.reject(notify("E"), "late")
	h.reject(command{Op: "close", ID: "P"}, "pending")
	h.ok(authorize("A"), apply("A", "51"), command{Op: "close", ID: "P"})
	h.read("exposure", "P", "0:51:49")
	h.read("statement", "P", "4:1:51:49:860")
}

func TestCoverageWindowsAndFrozenEvidence(t *testing.T) {
	h, p := quoted(t)
	h.ok(bind())
	for row, code := range map[string]string{
		"asset:X:25:25:0:4:500": "mismatch",
		"asset:U:25:25:0:4:500": "uncovered",
		"asset:U:24:25:0:4:500": "early",
	} {
		p.finding = row
		h.reject(notify("A"), code)
	}
	p.finding = "asset:U:24:25:0:4:500"
	h.ok(command{Op: "advance", Day: 2}, notify("A"))
	p.finding = "different:U:1:2:0:0:1"
	h.read("loss", "A", "asset:24:25:4:500")
	h.reject(adjust("A", 501), "invalid")
	h.ok(adjust("A", 0))
	h.read("exposure", "P", "0:0:100")
	h.call = nil
	h.reject(command{Op: "notify", ID: "B", Ref: "P", Key: "eventA", Actor: "issuer"}, "duplicate")
}

func TestFieldFindingFeedsCoverAcrossIndependentClocks(t *testing.T) {
	field := fieldHistory(t)
	field.ok(
		command{Op: "commission", ID: "site", Ref: "asset", Actor: "custodian", Amount: 1_000_000, Kind: "power"},
		command{Op: "report", ID: "eventA", Ref: "site", Actor: "reporter", Kind: "outage"},
		command{Op: "triage", ID: "eventA", Actor: "custodian", Units: 720},
		command{Op: "dispatch", ID: "eventA", Ref: "w", Key: "cert"},
		command{Op: "begin", ID: "eventA", Ref: "w"},
		command{Op: "advance", Day: 1_000_000},
		command{Op: "restore", ID: "eventA", Ref: "w", Amount: 1_000_000},
	)
	h, p := quoted(t)
	h.ok(bind())
	h.call = func(service string, c command) wire.Result {
		if service != "outage" {
			return p.call(service, c)
		}
		if c != (command{Op: "finding", ID: "eventA"}) {
			t.Fatalf("unexpected finding request %+v", c)
		}
		_, r := field.handler(field.payload, c, nil)
		return r
	}
	h.reject(notify("A"), "conflict")
	field.ok(command{Op: "verify", ID: "eventA", Actor: "v", Kind: "pass"})
	h.reject(notify("A"), "early")
	h.ok(command{Op: "advance", Day: 41667}, command{Op: "lapse", ID: "P"}, notify("A"), adjust("A", 1_000_000))
	h.read("loss", "A", "asset:1:1000000:1000000:999999000000")
	h.step(command{Op: "history", ID: "A"}, "ok", map[string]string{"1": "adjuster:1000000:999995:100"})
	h.ok(command{Op: "withdraw", ID: "A", Actor: "owner"}, command{Op: "close", ID: "P"})
	h.read("statement", "P", "1:0:0:100:1000000000000")
}
