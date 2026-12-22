package adapter

import (
	"bytes"
	"network/wire"
	"reflect"
	"testing"
)

type assuranceTest struct {
	t     *testing.T
	state []byte
}

func (a *assuranceTest) step(c wire.Command, code, service string, request wire.Command, reply wire.Result) map[string]string {
	a.t.Helper()
	called := false
	next, r := Assurance(a.state, c, func(got string, q wire.Command) wire.Result {
		if called || got != service || q != request {
			a.t.Fatalf("%v called %s %v", c, got, q)
		}
		called = true
		return reply
	})
	if called != (service != "") || r.Code != code || (code != "ok" || r.Rows != nil) && !bytes.Equal(next, a.state) {
		a.t.Fatalf("%v got %v, expected %s (peer called %v)", c, r, code, called)
	}
	a.state = next
	return r.Rows
}

func (a *assuranceTest) local(c wire.Command, code string) map[string]string {
	a.t.Helper()
	return a.step(c, code, "", wire.Command{}, wire.Result{})
}

func (a *assuranceTest) observe(c wire.Command, service, op, id, value string) {
	a.t.Helper()
	a.step(c, "ok", service, wire.Command{Op: op, ID: id}, wire.Result{Code: "ok", Rows: map[string]string{id: value}})
}

func (a *assuranceTest) retry(op, id, service string, q wire.Command, recovery string) {
	a.t.Helper()
	c := wire.Command{Op: op, ID: id}
	a.step(c, "deferred", service, q, wire.Result{Code: "lost"})
	a.step(c, "ok", service, q, wire.Result{Code: recovery})
	a.local(c, "ok")
}

func (a *assuranceTest) view(op, id string, v int, want string) {
	a.t.Helper()
	if r := a.local(wire.Command{Op: op, ID: id, Version: v}, "ok"); r[id] != want || len(r) != 1 {
		a.t.Fatalf("%s got %v, want %s", op, r, want)
	}
}

func criticalIncident(t *testing.T) *assuranceTest {
	a := &assuranceTest{t: t}
	c := wire.Command{Op: "incident", ID: "i", Ref: "lot", SKU: "x", Kind: "critical", Actor: "rep"}
	q := wire.Command{Op: "trace", ID: "lot"}
	trace := wire.Result{Code: "ok", Rows: map[string]string{"a": "x:2:running:0:0", "b": "y:6:stocked:6:6"}}
	a.step(c, "unexposed", "plant", q, trace)
	trace.Rows["c"] = "x:4:stocked:3:2"
	a.step(c, "ok", "plant", q, trace)
	c.ID = "another"
	a.local(c, "duplicate")
	a.local(wire.Command{Op: "authorize", ID: "i", Actor: "lead", Amount: 110, Day: 3}, "ok")
	return a
}

func TestAssuranceContainmentRecovery(t *testing.T) {
	a := criticalIncident(t)
	if got := a.local(wire.Command{Op: "scope", ID: "i"}, "ok"); !reflect.DeepEqual(got, map[string]string{"a": "2:running:0:0", "c": "4:stocked:3:2"}) {
		t.Fatal(got)
	}
	a.local(wire.Command{Op: "hold", ID: "h", Ref: "i", Site: "s", Units: 2}, "ok")
	a.retry("isolate", "h", "warehouse", wire.Command{Op: "reserve", ID: "Q~h", Site: "s", SKU: "x", Units: 2}, "duplicate")
	a.local(wire.Command{Op: "grade", ID: "h", Actor: "qc", Kind: "release"}, "invalid")
	a.local(wire.Command{Op: "grade", ID: "h", Actor: "qc", Kind: "destroy"}, "ok")
	a.view("compliance", "i", 0, "2:0:2:0:0:0:0:0:0")
	a.retry("dispose", "h", "warehouse", wire.Command{Op: "dispatch", ID: "Q~h"}, "conflict")
	a.local(wire.Command{Op: "hold", ID: "second", Ref: "i", Site: "s", Units: 1}, "excess")
	a.view("compliance", "i", 0, "2:0:0:2:0:0:0:0:0")
	a.local(wire.Command{Op: "close", ID: "i", Actor: "review"}, "ok")
}

func TestAssuranceEscalationReliefAndHistoricalEvidence(t *testing.T) {
	a := criticalIncident(t)
	a.observe(wire.Command{Op: "alert", ID: "a", Ref: "i", Key: "b"}, "service", "bulletin", "b", "x:site:3:active:0")
	a.observe(wire.Command{Op: "notice", ID: "n", Ref: "a", Key: "d"}, "service", "device", "d", "S~sale:p:owner:1:9:active:0:10:-")
	a.observe(wire.Command{Op: "screen", ID: "n"}, "sales", "progress", "sale", "o:seller:exported:p:1:1:-")
	a.observe(wire.Command{Op: "identify", ID: "n"}, "sales", "offer", "o", "buyer:x:s:1:t:-:-:10:0:0:10:r:10:2:won")
	esc := wire.Command{Op: "escalate", ID: "n", Actor: "lead"}
	a.local(esc, "early")
	a.local(wire.Command{Op: "advance", Day: 4}, "ok")
	a.local(esc, "ok")
	a.local(wire.Command{Op: "acknowledge", ID: "n", Actor: "owner"}, "ok")
	a.local(esc, "duplicate")
	a.local(wire.Command{Op: "audit", ID: "before", Ref: "i"}, "ok")
	a.observe(wire.Command{Op: "verify", ID: "n", Ref: "t"}, "service", "case", "t", "d:owner:site:2:b:1:closed:tech:v:3")
	a.view("compliance", "i", 0, "2:1:0:0:0:0:1:0:1")
	a.local(wire.Command{Op: "hold", ID: "h", Ref: "i", Site: "s", Units: 1}, "ok")
	a.retry("isolate", "h", "warehouse", wire.Command{Op: "reserve", ID: "Q~h", Site: "s", SKU: "x", Units: 1}, "duplicate")
	a.local(wire.Command{Op: "grade", ID: "h", Actor: "qc", Kind: "destroy"}, "ok")
	a.retry("dispose", "h", "warehouse", wire.Command{Op: "dispatch", ID: "Q~h"}, "conflict")
	closeCase := wire.Command{Op: "close", ID: "i", Actor: "review"}
	a.view("cost", "i", 0, "0:0:0:0:110")
	a.local(closeCase, "incomplete")
	a.local(wire.Command{Op: "relief", ID: "g", Ref: "n", Actor: "lead", Amount: 80}, "ok")
	a.local(wire.Command{Op: "approve", ID: "g", Actor: "owner"}, "forbidden")
	a.local(wire.Command{Op: "approve", ID: "g", Actor: "finance"}, "ok")
	a.retry("issue", "g", "merchant", wire.Command{Op: "payout", ID: "Q~g", Actor: "finance", Amount: 80}, "duplicate")
	a.local(closeCase, "pending")
	a.observe(wire.Command{Op: "settle", ID: "g"}, "merchant", "payment", "Q~g", "payout:-:80:0:settled:finance:bank:7:0")
	a.view("grant", "g", 0, "n:80:paid:finance:7")
	a.local(closeCase, "ok")
	a.view("case", "i", 1, "lot:x:critical:rep:closed:1")
	a.view("cost", "i", 0, "0:0:0:80:0")
	const earlier = "i:4:active:2:1:0:0:0:1:0:1:1"
	a.view("evidence", "before", 1, earlier)
	a.view("evidence", "before", 0, earlier+":0:0:0:0:0")
}
