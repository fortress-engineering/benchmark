// Package repairs owns the service job from initial diagnosis to delivery.
package repairs

import "network/decision"

type Intake struct {
	Device, Owner, Site, Recall string
	Opened, Ceiling, Deductible int
	Covered                     bool
}
type Quote struct{ Total, Benefit int }

func (q Quote) Due() int { return q.Total - q.Benefit }

type Ticket struct {
	Intake
	Status, Diagnosis, Technician, Visit string
	Labor, Closed                        int
	Lines                                map[string]*Part
	Agreed                               *Quote
}

func Open(i Intake) *Ticket { return &Ticket{Intake: i, Status: "open", Lines: map[string]*Part{}} }

func (t *Ticket) Require(status string) decision.Code {
	if t == nil {
		return decision.Missing
	}
	if t.Status != status {
		return decision.Conflict
	}
	return decision.OK
}

func (t *Ticket) Diagnose(actor, kind string, labor int) decision.Code {
	if d := t.Require("open"); d != decision.OK {
		return d
	}
	if actor == t.Owner {
		return decision.Forbidden
	}
	if kind != "wear" && kind != "damage" && kind != "failure" || labor < 1 || labor > 1000000 {
		return decision.Invalid
	}
	if kind == "damage" && t.Recall == "" {
		t.Covered = false
	}
	t.Technician, t.Diagnosis, t.Labor, t.Status = actor, kind, labor, "estimated"
	return decision.OK
}

func (t *Ticket) Estimate() (Quote, decision.Code) {
	if t == nil {
		return Quote{}, decision.Missing
	}
	if t.Agreed != nil {
		return *t.Agreed, decision.OK
	}
	if t.Status != "estimated" {
		return Quote{}, decision.Conflict
	}
	q := Quote{Total: t.Labor}
	for _, part := range t.Lines {
		if part.Status != "withdrawn" {
			q.Total += part.Extended
		}
	}
	switch {
	case t.Recall != "":
		q.Benefit = q.Total
	case t.Covered:
		q.Benefit = min(t.Ceiling, max(0, q.Total-t.Deductible))
	}
	return q, decision.OK
}

func (t *Ticket) Consent(actor string, amount int) decision.Code {
	if d := t.Require("estimated"); d != decision.OK {
		return d
	}
	if actor != t.Owner {
		return decision.Forbidden
	}
	q, _ := t.Estimate()
	if amount != q.Due() {
		return "mismatch"
	}
	t.Agreed, t.Status = &q, "accepted"
	return decision.OK
}
func (t *Ticket) Cancel(actor string) decision.Code {
	if t == nil {
		return decision.Missing
	}
	if t.Status != "open" && t.Status != "estimated" {
		return decision.Conflict
	}
	if actor != t.Owner {
		return decision.Forbidden
	}
	t.Status = "cancelled"
	return decision.OK
}

type Carrier interface {
	Book(id, device, site string) decision.Code
	Delivered(id string) decision.Code
}

func (t *Ticket) Release(id string, balance int, carrier Carrier) decision.Code {
	if t == nil {
		return decision.Missing
	}
	if t.Status == "outbound" || t.Status == "closed" {
		return decision.OK
	}
	if t.Status != "repaired" {
		return decision.Conflict
	}
	if balance != 0 {
		return "balance"
	}
	if d := carrier.Book(id, t.Device, t.Site); d != decision.OK {
		return d
	}
	t.Status = "outbound"
	return decision.OK
}
func (t *Ticket) Close(id string, today int, carrier Carrier) decision.Code {
	if t == nil {
		return decision.Missing
	}
	if t.Status == "closed" {
		return decision.OK
	}
	if t.Status != "outbound" {
		return decision.Conflict
	}
	if d := carrier.Delivered(id); d != decision.OK {
		return d
	}
	t.Status, t.Closed = "closed", today
	return decision.OK
}
