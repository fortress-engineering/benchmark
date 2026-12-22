// Package factor coordinates applications, credit decisions and collections.
// Each use case operates on one isolated working copy of the credit book.
package factor

import "network/group/capital/internal/lending"

type Unit struct{ Company, Status string }
type Transfer struct {
	Principal int64
	Status    string
}

type Authorities interface {
	Unit(id string) (Unit, string)
	Receivable(id string) (lending.Invoice, string)
	Transfer(id string) (Transfer, string)
	SignRelease(id, actor, mandate, unit string, amount int64) string
}

type Office struct {
	*lending.Book
	Peers Authorities
}

func (o Office) Advance(day int) string {
	if day <= o.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	o.Today = day
	return ""
}

func (o Office) Line(id, site, actor string, terms lending.Terms) string {
	if o.Facilities[id] != nil {
		return "duplicate"
	}
	if !terms.Valid() {
		return "invalid"
	}
	unit, fail := o.Peers.Unit(site)
	if fail != "" {
		return fail
	}
	if unit.Status != "active" {
		return "conflict"
	}
	o.Facilities[id] = &lending.Facility{Unit: site, Company: unit.Company, Underwriter: actor, Terms: terms, Status: "available"}
	return ""
}

func (o Office) Freeze(id string, frozen bool) string {
	f := o.Facilities[id]
	if f == nil {
		return "missing"
	}
	from, to := "available", "frozen"
	if !frozen {
		from, to = to, from
	}
	if f.Status != from {
		return "conflict"
	}
	f.Status = to
	return ""
}

func (o Office) Revise(id string, terms lending.Terms) string {
	f := o.Facilities[id]
	if f == nil {
		return "missing"
	}
	if f.Status != "available" {
		return "conflict"
	}
	if !terms.Valid() {
		return "invalid"
	}
	if total, _ := o.Committed(id, ""); total > terms.Limit {
		return "limit"
	}
	f.Terms = terms
	return ""
}

func (o Office) Cap(id, facility, buyer string, amount int64) string {
	if o.Sublimits[id] != nil {
		return "duplicate"
	}
	f := o.Facilities[facility]
	if f == nil {
		return "missing"
	}
	if f.Status != "available" {
		return "conflict"
	}
	for _, s := range o.Sublimits {
		if s.Facility == facility && s.Buyer == buyer {
			return "duplicate"
		}
	}
	if !lending.Positive(amount) {
		return "invalid"
	}
	o.Sublimits[id] = &lending.Sublimit{Facility: facility, Buyer: buyer, Cap: amount}
	return ""
}

func (o Office) Adjust(id string, amount int64) string {
	s := o.Sublimits[id]
	if s == nil {
		return "missing"
	}
	if !lending.Positive(amount) {
		return "invalid"
	}
	if _, used := o.Committed(s.Facility, id); amount < used {
		return "exposure"
	}
	s.Cap = amount
	return ""
}
