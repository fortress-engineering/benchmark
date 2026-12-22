package capital

import (
	"network/group/capital/internal/reconciliation"
	"network/wire"
)

// Control handles a single reconciliation command.
func Control(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return handle(previous, "control/v1", reconciliation.New, func(r *reconciliation.Register) wire.Result {
		return reconcile(r, c, peers{call})
	})
}

func reconcile(r *reconciliation.Register, c wire.Command, p peers) wire.Result {
	id := c.ID
	switch c.Op {
	case "import":
		return reply(r.Import(id, c.Actor, p))
	case "evidence":
		return reply(r.Record(id, c.Ref, c.Kind, c.Key, c.Actor, p))
	case "open":
		return reply(r.Open(id, c.Ref, c.Actor, int64(c.Day)))
	case "advance":
		return reply(r.Advance(int64(c.Day)))
	case "escalate":
		return reply(r.Escalate(id, c.Actor))
	case "reject":
		return reply(r.Reject(id, c.Ref, c.Actor))
	case "resolve":
		return reply(r.Resolve(id, c.Actor))
	case "action":
		return reply(r.Refer(id, c.Actor, c.Ref))
	case "approve":
		return reply(r.Approve(id, c.Actor))
	case "propose":
		return reply(r.Propose(id, c.Actor))
	case "abandon":
		return reply(r.Abandon(id, c.Actor))
	case "seal":
		return reply(r.Seal(id, c.Actor, c.Ref, c.Site, p))
	default:
		return reconciliationView(r, c)
	}
}

func reconciliationView(r *reconciliation.Register, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "statement":
		s := r.Statements[id]
		if s == nil {
			return reply("missing")
		}
		a := r.Allocation(id)
		return one(id, s.Period, s.Facility, s.Principal, s.Maker, s.Reconciler, s.Status, a.Count, a.Applied, a.Variance)
	case "proof":
		p := r.Evidence[id]
		if p == nil {
			return reply("missing")
		}
		return one(id, p.Statement, p.Kind, p.Key, p.Amount, p.Status, p.Reviewer)
	case "case":
		investigation := r.Cases[id]
		if investigation == nil {
			return reply("missing")
		}
		return one(id, investigation.Statement, investigation.Investigator, investigation.Deadline, investigation.Status)
	case "ticket":
		ticket, ok := r.Tickets[id]
		if !ok {
			return reply("missing")
		}
		return one(id, ticket.Evidence, ticket.Actor, ticket.Period)
	case "register":
		close := r.Closes[id]
		if close == nil {
			return reply("missing")
		}
		return one(id, close.Period, close.Preparer, close.Statements, close.Corrections, close.Gross, close.Status)
	case "period":
		return one("current", r.Period, r.Today, r.Pending)
	case "queue":
		rows := map[string]string{}
		for key, a := range r.Queue() {
			rows[key] = row(a.Statement, a.Deadline, a.LateDays)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "history":
		proofs, err := r.History(id)
		if err != "" {
			return reply(err)
		}
		rows := map[string]string{}
		for key, p := range proofs {
			rows[key] = row(p.Statement, p.Kind, p.Amount, p.Status)
		}
		return wire.Result{Code: "ok", Rows: rows}
	default:
		return reply("unknown")
	}
}
