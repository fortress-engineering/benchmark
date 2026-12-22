package capital

import (
	"fmt"

	"network/wire"
)

type investigation struct {
	Statement, Investigator, InitialInvestigator, Status string
	Deadline                                             int
}

type ticket struct {
	Evidence, Actor string
	Period          int
}

func (b *cashBook) investigate(c wire.Command) wire.Result {
	if c.Op == "queue" {
		rows := make(map[string]string)
		for id, v := range b.Cases {
			if v.Status != "resolved" {
				rows[id] = fmt.Sprintf("%s:%d:%d", v.Statement, v.Deadline, max(0, b.Today-v.Deadline))
			}
		}
		return wire.Result{Code: "ok", Rows: rows}
	}
	v := b.Cases[c.ID]
	if c.Op == "open" {
		if v != nil {
			return code("duplicate")
		}
		s := b.Statements[c.Ref]
		if s == nil {
			return code("missing")
		}
		if s.Status != "flagged" && s.Status != "unmatched" {
			return code("conflict")
		}
		if c.Actor == s.Maker || c.Actor == s.Reconciler {
			return code("separation")
		}
		if c.Day < 1 || c.Day > 30 {
			return code("invalid")
		}
		b.Cases[c.ID] = &investigation{Statement: c.Ref, Investigator: c.Actor, InitialInvestigator: c.Actor, Status: "open", Deadline: b.Today + c.Day}
		s.Status = "investigating"
		return code("ok")
	}
	if v == nil {
		return code("missing")
	}
	if c.Op == "case" {
		return row(c.ID, "%s:%s:%d:%s", v.Statement, v.Investigator, v.Deadline, v.Status)
	}
	if v.Status == "resolved" {
		return code("conflict")
	}
	s := b.Statements[v.Statement]
	if c.Op == "escalate" {
		if v.Status != "open" {
			return code("conflict")
		}
		if b.Today <= v.Deadline {
			return code("early")
		}
		if c.Actor == s.Maker || c.Actor == s.Reconciler || c.Actor == v.Investigator {
			return code("separation")
		}
		v.Investigator, v.Status = c.Actor, "escalated"
		return code("ok")
	}
	if c.Actor != v.Investigator {
		return code("denied")
	}
	switch c.Op {
	case "reject":
		p := b.Evidence[c.Ref]
		if p == nil {
			return code("missing")
		}
		if p.Status != "accepted" {
			return code("conflict")
		}
		if p.Statement != v.Statement {
			return code("mismatch")
		}
		p.Status, p.Reviewer = "rejected", c.Actor
	case "resolve":
		if !b.matches(v.Statement) {
			return code("variance")
		}
		v.Status, s.Status = "resolved", "matched"
	}
	return code("ok")
}

func (b *cashBook) review(c wire.Command) wire.Result {
	switch c.Op {
	case "action":
		p := b.Evidence[c.ID]
		if p == nil {
			return code("missing")
		}
		if p.Status != "rejected" {
			return code("conflict")
		}
		s := b.Statements[p.Statement]
		if c.Actor == p.Reviewer || c.Actor == s.Reconciler {
			return code("separation")
		}
		if b.Tickets[c.Ref] != nil {
			return code("duplicate")
		}
		b.Tickets[c.Ref] = &ticket{Evidence: c.ID, Actor: c.Actor, Period: s.Period}
		p.Status = "referred"
	case "ticket":
		t := b.Tickets[c.ID]
		if t == nil {
			return code("missing")
		}
		return row(c.ID, "%s:%s:%d", t.Evidence, t.Actor, t.Period)
	case "approve":
		s := b.Statements[c.ID]
		if s == nil {
			return code("missing")
		}
		if s.Status != "matched" {
			return code("conflict")
		}
		if c.Actor == s.Maker || c.Actor == s.Reconciler {
			return code("separation")
		}
		for _, v := range b.Cases {
			if v.Statement == c.ID && (c.Actor == v.Investigator || c.Actor == v.InitialInvestigator) {
				return code("separation")
			}
		}
		for _, p := range b.Evidence {
			if p.Statement == c.ID && p.Status == "rejected" {
				return code("remedy")
			}
		}
		s.Status = "verified"
	}
	return code("ok")
}
