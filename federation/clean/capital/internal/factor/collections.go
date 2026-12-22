package factor

import "network/group/capital/internal/lending"

func (o Office) Collect(id, loan string) string {
	if o.Recoveries[id] != nil {
		return "duplicate"
	}
	l := o.Loans[loan]
	if l == nil {
		return "missing"
	}
	if l.Status != "live" && l.Status != "overdue" {
		return "conflict"
	}
	bill, fail := o.Peers.Receivable(l.Invoice)
	if fail != "" {
		return fail
	}
	if bill.Base != l.Base || bill.Buyer != o.Sublimits[l.Sublimit].Buyer {
		return "mismatch"
	}
	cash := bill.Paid - l.Balance.ObservedPaid
	if cash <= 0 {
		return "unchanged"
	}
	o.Recoveries[id] = l.Apply(loan, o.Today, "", cash)
	return ""
}

func (o Office) Recourse(id, loan, wire string) string {
	if o.Recoveries[id] != nil {
		return "duplicate"
	}
	l := o.Loans[loan]
	if l == nil {
		return "missing"
	}
	if l.Status != "overdue" {
		return "conflict"
	}
	if o.Used(wire) {
		return "duplicate"
	}
	payment, fail := o.Peers.Transfer(wire)
	if fail != "" {
		return fail
	}
	if payment.Status != "final" {
		return "waiting"
	}
	o.Recoveries[id] = l.Apply(loan, o.Today, wire, payment.Principal)
	return ""
}

func (o Office) Age(id string) string {
	l := o.Loans[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "live" {
		return "conflict"
	}
	if o.Today <= l.Due {
		return "early"
	}
	l.Status = "overdue"
	return ""
}

func (o Office) Contest(id, actor string) string {
	l := o.Loans[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "overdue" {
		return "conflict"
	}
	if actor != l.Requester {
		return "denied"
	}
	l.Status = "disputed"
	return ""
}

func (o Office) Uphold(id, actor string) string {
	l := o.Loans[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "disputed" {
		return "conflict"
	}
	if actor != o.Facilities[o.Sublimits[l.Sublimit].Facility].Underwriter {
		return "denied"
	}
	l.Status = "overdue"
	return ""
}

func (o Office) WriteOff(id, actor string) string {
	l := o.Loans[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "disputed" {
		return "conflict"
	}
	if actor == l.Requester || actor == o.Facilities[o.Sublimits[l.Sublimit].Facility].Underwriter {
		return "separation"
	}
	if o.Today <= l.Due+30 {
		return "early"
	}
	l.WriteOff(o.Today)
	return ""
}

func (o Office) Release(id string) string {
	l := o.Loans[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "repaid" {
		return "conflict"
	}
	l.Status = "released"
	return ""
}

func (o Office) Exposure(id string) (lending.Exposure, string) {
	l := o.Loans[id]
	if l == nil {
		return lending.Exposure{}, "missing"
	}
	if l.Wire == "" {
		return lending.Exposure{}, "conflict"
	}
	return l.Exposure(o.Today), ""
}

type Position struct {
	Buyer, Status string
	lending.Exposure
}

func (o Office) Portfolio(id string) (map[string]Position, string) {
	if o.Facilities[id] == nil {
		return nil, "missing"
	}
	positions := map[string]Position{}
	for key, l := range o.Loans {
		s := o.Sublimits[l.Sublimit]
		if l.Wire != "" && s.Facility == id {
			positions[key] = Position{Buyer: s.Buyer, Status: l.Status, Exposure: l.Exposure(o.Today)}
		}
	}
	return positions, ""
}
