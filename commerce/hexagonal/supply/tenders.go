package supply

import "network/application"

type Tender struct {
	Plan, Actor, Status, WinningQuote string
	Units, Deadline                   int
	Bids                              map[string]string // vendor to quote ID
}

func (o *Office) Solicit(id, plan string, units, deadline int, actor string) application.Status {
	if o.Tenders[id] != nil {
		return application.Duplicate
	}
	p := o.Plans[plan]
	if p == nil {
		return application.Missing
	}
	if p.Observed != o.Today {
		return "stale"
	}
	if units <= 0 || units > p.Recommended || deadline <= o.Today {
		return application.Invalid
	}
	p.Recommended -= units
	o.Tenders[id] = &Tender{Plan: plan, Actor: actor, Status: "bidding", Units: units, Deadline: deadline, Bids: make(map[string]string)}
	return application.OK
}

func (o *Office) bidding(id string) (*Tender, application.Status) {
	t := o.Tenders[id]
	if t == nil {
		return nil, application.Missing
	}
	if t.Status != "bidding" {
		return nil, application.Conflict
	}
	return t, application.OK
}

func (o *Office) Withdraw(id, actor string) application.Status {
	t, status := o.bidding(id)
	if status != application.OK {
		return status
	}
	if t.Actor != actor {
		return application.Forbidden
	}
	t.Status = "withdrawn"
	o.Plans[t.Plan].Observation = Observation{}
	return application.OK
}
