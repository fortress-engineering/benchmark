package main

import (
	"network/containment"
	"network/decision"
	"network/relief"
	"network/wire"
)

func init() { wire.Register("assurance", assurance) }

type assuranceOffice struct {
	Today  int
	Cases  containment.Register
	Grants relief.Grants
	Audits map[string]assuranceAudit
}

// Both reports are value types. A historical read never consults the
// current population, grant ledger or business clock.
type assuranceAudit struct {
	Incident, Status string
	Day              int
	Compliance       containment.Compliance
	Cost             relief.Cost
}

func assurance(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	o := assuranceOffice{Today: 1, Cases: containment.New(), Grants: relief.Grants{}, Audits: map[string]assuranceAudit{}}
	restore(previous, &o)
	if r, ok := o.read(c); ok {
		return previous, r
	}
	d := o.execute(c, assuranceGateway{gateway{call}})
	return commit(previous, &o, answer(d))
}

func (o *assuranceOffice) execute(c wire.Command, p assuranceGateway) decision.Code {
	id, ref, actor, today := c.ID, c.Ref, c.Actor, o.Today
	r := o.Cases
	switch c.Op {
	case "advance":
		if c.Day <= today || c.Day > 365000 {
			return "stale"
		}
		o.Today = c.Day
		return decision.OK
	case "incident":
		return r.Open(id, ref, c.SKU, c.Kind, actor, today, p)
	case "authorize":
		return r.Incidents[id].Authorize(actor, c.Amount, c.Day, today)
	case "dismiss":
		return r.Incidents[id].Dismiss(actor)
	case "alert":
		return r.Publish(id, ref, c.Key, p)
	case "hold":
		return r.Request(id, ref, c.Site, c.Units, today)
	case "isolate":
		return r.Isolate(id, p)
	case "grade":
		return r.Grade(id, actor, c.Kind)
	case "dispose":
		return r.Dispose(id, p)
	case "notice":
		return r.Propose(id, ref, c.Key, today, p)
	case "screen":
		return r.Notices[id].Screen(p)
	case "identify":
		return r.Identify(id, today, p)
	case "acknowledge":
		return r.Notices[id].Acknowledge(actor)
	case "verify":
		return r.Verify(id, ref, p)
	case "escalate":
		return r.Escalate(id, actor, today)
	case "relief":
		return o.propose(c)
	case "approve":
		return o.Grants[id].Approve(actor)
	case "issue":
		return o.Grants.Issue(id, p)
	case "settle":
		return o.Grants.Settle(id, p)
	case "audit":
		if _, exists := o.Audits[id]; exists {
			return decision.Duplicate
		}
		if r.Incidents[ref] == nil {
			return decision.Missing
		}
		o.Audits[id] = o.capture(ref)
		return decision.OK
	case "close":
		if r.Incidents[id] == nil {
			return decision.Missing
		}
		a := o.capture(id)
		return r.Incidents[id].Close(actor, a.Compliance, a.Cost.Pending(), a.Cost.Unprovided > 0)
	}
	return decision.Unknown
}

func (o assuranceOffice) propose(c wire.Command) decision.Code {
	if o.Grants[c.ID] != nil {
		return decision.Duplicate
	}
	n := o.Cases.Notices[c.Ref]
	if d := n.Require("remedied"); d != decision.OK {
		return d
	}
	i := o.Cases.Incidents[n.Incident]
	if d := i.Require("active"); d != decision.OK {
		return d
	}
	if i.Severity == "advisory" {
		return "excluded"
	}
	m := relief.Mandate{Incident: n.Incident, Notice: c.Ref, Reporter: i.Reporter, Coordinator: i.Coordinator, Owner: n.Owner, Cap: i.Cap}
	return o.Grants.Propose(c.ID, m, c.Actor, c.Amount)
}

func (o assuranceOffice) capture(id string) assuranceAudit {
	i := o.Cases.Incidents[id]
	c := o.Cases.Compliance(id, o.Today)
	cap := i.Cap
	if i.Severity == "advisory" {
		cap = 0
	}
	return assuranceAudit{Incident: id, Status: i.Status, Day: o.Today, Compliance: c, Cost: o.Grants.Cost(id, c.Resolved, cap)}
}
