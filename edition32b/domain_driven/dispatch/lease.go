package dispatch

import "network/decision"

type Lease struct {
	Job, Worker string
	Start, End  int
	Renewed     bool
	Status      string
	Finished    int
}

// Check identity before expiry, and expiry before suspension. Neither
// a pause nor a renewal changes the identity of a valid lease.
func (b Board) authorize(l *Lease, actor string, today int) decision.Code {
	if l == nil {
		return decision.Missing
	}
	if l.Status != "active" {
		return decision.Conflict
	}
	if l.Worker != actor {
		return decision.Forbidden
	}
	if l.End < today {
		return "expired"
	}
	if b.Workers[actor].Suspended {
		return decision.Forbidden
	}
	return decision.OK
}

func (b Board) Renew(id, actor string, today int) decision.Code {
	l := b.Leases[id]
	if d := b.authorize(l, actor, today); d != decision.OK {
		return d
	}
	if l.Renewed {
		return "limit"
	}
	w := b.Workers[actor]
	end := min(w.Through, l.End+b.Lanes[w.Lane].Duration)
	if end <= l.End {
		return "horizon"
	}
	l.End, l.Renewed = end, true
	return decision.OK
}

func (l *Lease) finish(reason string, today int) {
	l.Status, l.Finished = reason, today
}
