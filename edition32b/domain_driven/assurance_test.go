package main

import (
	"bytes"
	"network/wire"
	"testing"
)

type assuranceCmd = wire.Command

type assuranceHistory struct {
	t     *testing.T
	prior []byte
}

func (h *assuranceHistory) step(c assuranceCmd, want, service string, request assuranceCmd, reply wire.Result) {
	h.t.Helper()
	called := false
	next, r := assurance(h.prior, c, func(name string, q assuranceCmd) wire.Result {
		if called || name != service || q != request {
			h.t.Fatalf("%+v unexpected peer %s %+v", c, name, q)
		}
		called = true
		return reply
	})
	if called != (service != "") || r.Code != want || r.Rows != nil || (want != "ok" && !bytes.Equal(h.prior, next)) {
		h.t.Fatalf("%+v got %+v called %t want %s", c, r, called, want)
	}
	h.prior = next
}

func (h *assuranceHistory) local(c assuranceCmd, want string) {
	h.t.Helper()
	h.step(c, want, "", assuranceCmd{}, wire.Result{})
}

func (h *assuranceHistory) observe(c assuranceCmd, service, op, id, value string) {
	h.t.Helper()
	h.step(c, "ok", service, assuranceCmd{Op: op, ID: id}, row(id, "%s", value))
}

func (h *assuranceHistory) recover(c assuranceCmd, service string, q assuranceCmd, confirmation string) {
	h.t.Helper()
	h.step(c, "deferred", service, q, wire.Result{Code: "offline"})
	h.step(c, "deferred", service, q, wire.Result{Code: "lost"})
	h.step(c, "ok", service, q, wire.Result{Code: confirmation})
	h.local(c, "ok")
}

func (h *assuranceHistory) check(op, id, value string, version int) {
	h.t.Helper()
	next, r := assurance(h.prior, assuranceCmd{Op: op, ID: id, Version: version}, nil)
	if !bytes.Equal(next, h.prior) || r.Code != "ok" || len(r.Rows) != 1 || r.Rows[id] != value {
		h.t.Fatalf("%s got %+v want %s", op, r, value)
	}
}

func startAssurance(t *testing.T, severity string) *assuranceHistory {
	h := &assuranceHistory{t: t}
	c := assuranceCmd{Op: "incident", ID: "I", Ref: "Lot", SKU: "K", Kind: severity, Actor: "R"}
	q := assuranceCmd{Op: "trace", ID: "Lot"}
	h.step(c, "unexposed", "plant", q, row("X", "B:1:stocked:7:7"))
	h.step(c, "ok", "plant", q, wire.Result{Code: "ok", Rows: map[string]string{
		"J": "K:3:stocked:2:2", "P": "K:5:open:0:0", "X": "B:1:stocked:7:7",
	}})
	c.ID = "Other"
	h.local(c, "duplicate")
	h.local(assuranceCmd{Op: "authorize", ID: "I", Actor: "C", Day: 2, Amount: 100}, "ok")
	return h
}

func TestAssuranceExposureAndRecovery(t *testing.T) {
	h := startAssurance(t, "critical")
	h.check("case", "I", "Lot:K:critical:R:active:1", 1)
	h.local(assuranceCmd{Op: "hold", ID: "H", Ref: "I", Site: "W", Units: 1}, "ok")
	h.recover(assuranceCmd{Op: "isolate", ID: "H"}, "warehouse", assuranceCmd{Op: "reserve", ID: "Q~H", SKU: "K", Site: "W", Units: 1}, "duplicate")
	h.local(assuranceCmd{Op: "grade", ID: "H", Actor: "X", Kind: "release"}, "invalid")
	h.local(assuranceCmd{Op: "grade", ID: "H", Actor: "X", Kind: "destroy"}, "ok")
	h.recover(assuranceCmd{Op: "dispose", ID: "H"}, "warehouse", assuranceCmd{Op: "dispatch", ID: "Q~H"}, "conflict")
	h.check("custody", "H", "I:W:1:resolved:destroy:X", 0)
	closeCase := assuranceCmd{Op: "close", ID: "I", Actor: "Y"}
	h.local(closeCase, "incomplete")
	h.observe(assuranceCmd{Op: "alert", ID: "A", Ref: "I", Key: "B"}, "service", "bulletin", "B", "K:S:2:active:0")
	h.observe(assuranceCmd{Op: "notice", ID: "N", Ref: "A", Key: "D"}, "service", "device", "D", "S~Sale:P:Owner:1:5:active:0:10:-")
	h.local(assuranceCmd{Op: "hold", ID: "H2", Ref: "I", Site: "W", Units: 1}, "excess")
	h.observe(assuranceCmd{Op: "screen", ID: "N"}, "sales", "progress", "Sale", "O:A:exported:P:1:1:-")
	h.observe(assuranceCmd{Op: "identify", ID: "N"}, "sales", "offer", "O", "U:K:S:1:T:-:-:10:0:0:10:R:10:2:won")
	escalate := assuranceCmd{Op: "escalate", ID: "N", Actor: "C"}
	h.local(assuranceCmd{Op: "advance", Day: 2}, "ok")
	h.local(escalate, "early")
	h.local(assuranceCmd{Op: "advance", Day: 4}, "ok")
	h.local(escalate, "ok")
	h.local(escalate, "duplicate")
	h.local(assuranceCmd{Op: "audit", ID: "Past", Ref: "I"}, "ok")
	h.local(closeCase, "pending")
	h.local(assuranceCmd{Op: "acknowledge", ID: "N", Actor: "Owner"}, "ok")
	h.observe(assuranceCmd{Op: "verify", ID: "N", Ref: "T"}, "service", "case", "T", "D:Owner:S:1:B:1:closed:Tech:V:2")
	h.check("noticeview", "N", "A:D:Owner:Sale:O:remedied:1:T:2", 0)
	h.check("compliance", "I", "2:0:0:1:0:0:1:0:1", 0)
	h.check("cost", "I", "0:0:0:0:100", 0)
	h.local(closeCase, "incomplete")
	h.local(assuranceCmd{Op: "relief", ID: "G", Ref: "N", Actor: "C", Amount: 80}, "ok")
	h.local(assuranceCmd{Op: "approve", ID: "G", Actor: "Owner"}, "forbidden")
	h.local(assuranceCmd{Op: "approve", ID: "G", Actor: "Z"}, "ok")
	h.local(closeCase, "pending")
	h.recover(assuranceCmd{Op: "issue", ID: "G"}, "merchant", assuranceCmd{Op: "payout", ID: "Q~G", Amount: 80, Actor: "Z"}, "duplicate")
	settle := assuranceCmd{Op: "settle", ID: "G"}
	h.step(settle, "disputed", "merchant", assuranceCmd{Op: "payment", ID: "Q~G"}, row("Q~G", "payout:-:80:0:settled:Y:X:3:0"))
	h.observe(settle, "merchant", "payment", "Q~G", "payout:-:80:0:settled:Z:X:3:0")
	h.local(settle, "ok")
	h.local(closeCase, "ok")
	h.check("grant", "G", "N:80:paid:Z:3", 0)
	h.check("case", "I", "Lot:K:critical:R:closed:1:C:2:100:2", 0)
	past := "I:4:active:2:0:0:1:0:1:0:1:1"
	h.check("evidence", "Past", past, 1)
	h.check("evidence", "Past", past+":0:0:0:0:0", 0)
	_, r := assurance(h.prior, assuranceCmd{Op: "scope", ID: "I"}, nil)
	if len(r.Rows) != 2 || r.Rows["J"] != "3:stocked:2:2" || r.Rows["P"] != "5:open:0:0" {
		t.Fatal(r)
	}
}

func TestAssuranceExcludedCandidate(t *testing.T) {
	h := startAssurance(t, "advisory")
	h.local(assuranceCmd{Op: "hold", ID: "H", Ref: "I", Site: "S", Units: 1}, "excluded")
	h.observe(assuranceCmd{Op: "alert", ID: "A", Ref: "I", Key: "B"}, "service", "bulletin", "B", "K:S:2:active:0")
	n := assuranceCmd{Op: "notice", ID: "N", Ref: "A", Key: "D"}
	h.step(n, "excluded", "service", assuranceCmd{Op: "device", ID: "D"}, row("D", "Legacy:P:Owner:1:5:active:0:10:-"))
	h.observe(n, "service", "device", "D", "S~Sale:P:Owner:1:5:active:0:10:-")
	h.check("compliance", "I", "2:1:0:0:0:1:0:0:0", 0)
	h.observe(assuranceCmd{Op: "screen", ID: "N"}, "sales", "progress", "Sale", "O:A:exported:P:1:1:-")
	h.observe(assuranceCmd{Op: "identify", ID: "N"}, "sales", "offer", "O", "U:Other:S:1:T:-:-:10:0:0:10:R:10:2:won")
	h.check("compliance", "I", "2:2:0:0:0:0:0:0:0", 0)
	n.ID = "Again"
	h.local(n, "duplicate")
	h.local(assuranceCmd{Op: "close", ID: "I", Actor: "X"}, "ok")
}
