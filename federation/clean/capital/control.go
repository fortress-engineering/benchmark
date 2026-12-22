package capital

import (
	"encoding/json"
	"fmt"

	"network/group/capital/internal/control"
	"network/group/capital/internal/matching"
	"network/wire"
)

// Control runs a single incoming command against the reconciliation snapshot.
func Control(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var register *matching.Register
	if previous == nil {
		register = matching.NewRegister()
	} else if json.Unmarshal(previous, &register) != nil || register == nil || register.Today < 1 ||
		register.Today > 365000 || register.Period < 1 || register.Statements == nil || register.Proofs == nil ||
		register.Cases == nil || register.Tickets == nil || register.Closes == nil {
		panic("invalid control snapshot")
	}

	office := control.Office{Register: register, Peers: controlPeers{gateway{call}}}
	var fail string
	switch c.Op {
	case "import":
		fail = office.Import(c.ID, c.Actor)
	case "evidence":
		fail = office.Evidence(c.ID, c.Ref, c.Kind, c.Key, c.Actor)
	case "open":
		fail = office.Open(c.ID, c.Ref, c.Actor, c.Day)
	case "advance":
		fail = office.Advance(c.Day)
	case "escalate":
		fail = office.Escalate(c.ID, c.Actor)
	case "reject":
		fail = office.Reject(c.ID, c.Ref, c.Actor)
	case "resolve":
		fail = office.Resolve(c.ID, c.Actor)
	case "action":
		fail = office.Action(c.ID, c.Actor, c.Ref)
	case "approve":
		fail = office.Approve(c.ID, c.Actor)
	case "propose":
		fail = office.Propose(c.ID, c.Actor)
	case "abandon":
		fail = office.Abandon(c.ID, c.Actor)
	case "seal":
		fail = office.Seal(c.ID, c.Actor, c.Ref, c.Site)
	default:
		return previous, controlView(office, c)
	}
	return commit(previous, register, fail)
}

func controlView(o control.Office, c wire.Command) wire.Result {
	id := c.ID
	missing := wire.Result{Code: "missing"}
	switch c.Op {
	case "statement":
		s := o.Statements[id]
		if s == nil {
			return missing
		}
		a := o.Allocation(id)
		return row(id, fmt.Sprintf("%d:%s:%d:%s:%s:%s:%d:%d:%d", s.Period, s.Facility, s.Principal, s.Maker, s.Reconciler, s.Status, a.Accepted, a.Applied, a.Variance))
	case "proof":
		p := o.Proofs[id]
		if p == nil {
			return missing
		}
		return row(id, fmt.Sprintf("%s:%s:%s:%d:%s:%s", p.Statement, p.Kind, p.Key, p.Amount, p.Status, identifier(p.Reviewer)))
	case "case":
		i := o.Cases[id]
		if i == nil {
			return missing
		}
		return row(id, fmt.Sprintf("%s:%s:%d:%s", i.Statement, i.Investigator, i.Deadline, i.Status))
	case "ticket":
		t := o.Tickets[id]
		if t == nil {
			return missing
		}
		return row(id, fmt.Sprintf("%s:%s:%d", t.Evidence, t.Actor, t.Period))
	case "register":
		r := o.Closes[id]
		if r == nil {
			return missing
		}
		return row(id, fmt.Sprintf("%d:%s:%d:%d:%d:%s", r.Period, r.Preparer, r.Statements, r.Corrections, r.Gross, r.Status))
	case "period":
		return row("current", fmt.Sprintf("%d:%d:%s", o.Period, o.Today, identifier(o.Pending)))
	case "queue":
		rows := map[string]string{}
		for k, a := range o.Queue() {
			rows[k] = fmt.Sprintf("%s:%d:%d", a.Statement, a.Deadline, a.LateDays)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "history":
		proofs, fail := o.History(id)
		if fail != "" {
			return wire.Result{Code: fail}
		}
		rows := map[string]string{}
		for k, p := range proofs {
			rows[k] = fmt.Sprintf("%s:%s:%d:%s", p.Statement, p.Kind, p.Amount, p.Status)
		}
		return wire.Result{Code: "ok", Rows: rows}
	default:
		return wire.Result{Code: "unknown"}
	}
}
