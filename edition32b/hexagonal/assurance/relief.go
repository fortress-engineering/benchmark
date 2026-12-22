package assurance

import "network/application"

type Grant struct {
	Notice, Status, Approver string
	Amount, Period           int
}

func (o *Office) Relief(id, ref, actor string, amount int) application.Status {
	if o.Grants[id] != nil {
		return application.Duplicate
	}
	n := o.Notices[ref]
	if s := n.require("remedied"); s != application.OK {
		return s
	}
	i := o.Incidents[o.incidentOf(n)]
	if s := i.active(); s != application.OK {
		return s
	}
	if i.Severity == "advisory" {
		return "excluded"
	}
	if n.Grant != "" {
		return application.Duplicate
	}
	if actor != i.Coordinator {
		return application.Forbidden
	}
	if amount < 1 || amount > i.Cap {
		return application.Invalid
	}
	o.Grants[id] = &Grant{Notice: ref, Amount: amount, Status: "proposed"}
	n.Grant = id
	return application.OK
}

func (o *Office) Approve(id, actor string) application.Status {
	g := o.Grants[id]
	if g == nil {
		return application.Missing
	}
	if g.Status != "proposed" {
		return application.Conflict
	}
	n := o.Notices[g.Notice]
	if actor == n.Owner || !o.Incidents[o.incidentOf(n)].independent(actor) {
		return application.Forbidden
	}
	g.Status, g.Approver = "approved", actor
	return application.OK
}

func (o *Office) Issue(id string, cash Treasury) application.Status {
	g := o.Grants[id]
	if g == nil {
		return application.Missing
	}
	if g.Status == "issued" || g.Status == "paid" {
		return application.OK
	}
	if g.Status != "approved" {
		return application.Conflict
	}
	if s := cash.Payout(id, g.Approver, g.Amount); s != application.OK {
		return s
	}
	g.Status = "issued"
	return application.OK
}

func (o *Office) Settle(id string, cash Treasury) application.Status {
	g := o.Grants[id]
	if g == nil {
		return application.Missing
	}
	if g.Status == "paid" {
		return application.OK
	}
	if g.Status != "issued" {
		return application.Conflict
	}
	p, s := cash.Payment(id)
	if s != application.OK {
		return s
	}
	if !p.Settled {
		return application.Waiting
	}
	if p.Kind != "payout" || p.Amount != g.Amount || p.Originator != g.Approver {
		return application.Disputed
	}
	g.Status, g.Period = "paid", p.Period
	return application.OK
}
