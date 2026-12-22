package dispatch

import (
	"network/decision"
	"network/workflow"
)

type Executor interface {
	Execute(workflow.Action) decision.Code
}

// The stable action key survives lost acknowledgments, expiry and
// redrive. A new lease must never create a new commercial identity.
func (b Board) Deliver(id, actor string, today int, c workflow.Catalog, peer Executor) decision.Code {
	l := b.Leases[id]
	if l != nil && l.Status == "done" && l.Worker == actor {
		return decision.OK
	}
	if d := b.authorize(l, actor, today); d != decision.OK {
		return d
	}
	r, j := c.Lookup(l.Job)
	if d := peer.Execute(j.Action); d != decision.OK {
		return d
	}
	l.finish("done", today)
	r.Succeed(l.Job)
	return decision.OK
}

func (b Board) Fail(id, actor, kind string, today int, c workflow.Catalog) decision.Code {
	l := b.Leases[id]
	if d := b.authorize(l, actor, today); d != decision.OK {
		return d
	}
	if kind != "transient" && kind != "permanent" {
		return decision.Invalid
	}
	b.release(l, kind, today, c)
	return decision.OK
}

func (b Board) Reap(id string, today int, c workflow.Catalog) decision.Code {
	l := b.Leases[id]
	if l == nil {
		return decision.Missing
	}
	if l.Status != "active" {
		return decision.Conflict
	}
	if today <= l.End {
		return "early"
	}
	b.release(l, "expired", today, c)
	return decision.OK
}

func (b Board) release(l *Lease, reason string, today int, c workflow.Catalog) {
	r, j := c.Lookup(l.Job)
	l.finish(reason, today)
	j.Fail(today, b.Lanes[r.Lane].Attempts, reason == "permanent")
}
