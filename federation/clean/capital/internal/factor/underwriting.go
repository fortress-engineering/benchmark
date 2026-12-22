package factor

import "network/group/capital/internal/lending"

func (o Office) Apply(id, sub, invoice, actor string) string {
	if o.Loans[id] != nil {
		return "duplicate"
	}
	s := o.Sublimits[sub]
	if s == nil {
		return "missing"
	}
	f := o.Facilities[s.Facility]
	if f.Status != "available" {
		return "conflict"
	}
	if o.Pledged(invoice) {
		return "duplicate"
	}
	if f.Underwriter == actor {
		return "separation"
	}
	bill, fail := o.Peers.Receivable(invoice)
	if fail != "" {
		return fail
	}
	if bill.Buyer != s.Buyer {
		return "mismatch"
	}
	loan, fail := lending.Offer(sub, invoice, actor, bill, f.Terms, o.Today)
	if fail != "" {
		return fail
	}
	o.Loans[id] = loan
	return ""
}

func (o Office) Decline(id, actor string) string {
	l := o.Loans[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "proposed" {
		return "conflict"
	}
	if o.Facilities[o.Sublimits[l.Sublimit].Facility].Underwriter != actor {
		return "denied"
	}
	l.Status = "declined"
	return ""
}

func (o Office) Withdraw(id, actor string) string {
	l := o.Loans[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "proposed" && l.Status != "approved" {
		return "conflict"
	}
	if actor != l.Requester {
		return "denied"
	}
	l.Status = "withdrawn"
	return ""
}

func (o Office) Approve(id, actor, mandate string, amount int64) string {
	l := o.Loans[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "proposed" {
		return "conflict"
	}
	s := o.Sublimits[l.Sublimit]
	f := o.Facilities[s.Facility]
	if actor != f.Underwriter {
		return "denied"
	}
	if f.Status != "available" {
		return "conflict"
	}
	if o.Today >= l.Due {
		return "late"
	}
	if !lending.Positive(amount) || amount > l.Maximum {
		return "invalid"
	}
	total, buyer := o.Committed(s.Facility, l.Sublimit)
	if total+amount > f.Limit {
		return "limit"
	}
	if buyer+amount > s.Cap {
		return "exposure"
	}
	if fail := o.Peers.SignRelease(id, actor, mandate, f.Unit, amount); fail != "" {
		return fail
	}
	l.Principal, l.Status = amount, "approved"
	return ""
}

func (o Office) Fund(id, wire string) string {
	l := o.Loans[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "approved" {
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
	if payment.Principal != l.Principal {
		return "mismatch"
	}
	l.Fund(o.Today, wire)
	return ""
}
