package factoring

import (
	"fmt"
	"network/wire"
)

func (b *Book) Execute(c wire.Command, call wire.Call) wire.Result {
	if r, ok := b.query(c); ok {
		return r
	}
	code := b.perform(c, peers{call})
	if code == "" {
		code = "ok"
	}
	return wire.Result{Code: code}
}

func (b *Book) perform(c wire.Command, p peers) string {
	t := terms{Limit: int64(c.Amount), Margin: int64(c.Units), Fee: int64(c.Tax)}
	switch c.Op {
	case "advance":
		if c.Day <= b.Today {
			return "stale"
		}
		if c.Day > 365000 {
			return "invalid"
		}
		b.Today = c.Day
		return ""
	case "line":
		return b.open(c.ID, c.Site, c.Actor, t, p)
	case "freeze", "thaw", "revise":
		f := b.Facilities[c.ID]
		if f == nil {
			return "missing"
		}
		if c.Op == "freeze" {
			return f.changeAvailability("available", "frozen")
		}
		if c.Op == "thaw" {
			return f.changeAvailability("frozen", "available")
		}
		return f.revise(t)
	case "cap":
		if _, f := b.debtor(c.ID); f != nil {
			return "duplicate"
		}
		f := b.Facilities[c.Ref]
		if f == nil {
			return "missing"
		}
		return f.cap(c.ID, c.Key, int64(c.Amount))
	case "adjust":
		_, f := b.debtor(c.ID)
		if f == nil {
			return "missing"
		}
		return f.adjust(c.ID, int64(c.Amount))
	case "application":
		return b.apply(c.ID, c.Ref, c.Key, c.Actor, p)
	case "collect":
		return b.collect(c.ID, c.Ref, p)
	case "recourse":
		return b.recourse(c.ID, c.Ref, c.Key, p)
	case "decline", "withdraw", "approve", "fund", "age", "contest", "uphold", "writeoff", "release":
		f, l := b.loan(c.ID)
		if l == nil {
			return "missing"
		}
		switch c.Op {
		case "decline":
			return l.decline(c.Actor, f.Underwriter)
		case "withdraw":
			return l.withdraw(c.Actor)
		case "approve":
			return f.approve(l, c.Actor, int64(c.Amount), b.Today, p.mandate(c))
		case "fund":
			return b.fund(l, c.Ref, p)
		case "age":
			return l.age(b.Today)
		case "contest":
			return l.contest(c.Actor)
		case "uphold":
			return l.uphold(c.Actor, f.Underwriter)
		case "writeoff":
			return l.writeOff(c.Actor, f.Underwriter, b.Today)
		case "release":
			return l.release()
		}
	}
	return "unknown"
}

func optional(id string) string {
	if id == "" {
		return "-"
	}
	return id
}

func (b *Book) query(c wire.Command) (wire.Result, bool) {
	rows := map[string]string{}
	id := c.ID
	missing := wire.Result{Code: "missing"}
	switch c.Op {
	case "facility", "portfolio":
		f := b.Facilities[id]
		if f == nil {
			return missing, true
		}
		if c.Op == "facility" {
			rows[id] = fmt.Sprintf("%s:%s:%s:%d:%d:%d:%s:%d", f.Unit, f.Company, f.Underwriter, f.Terms.Limit, f.Terms.Margin, f.Terms.Fee, f.Status, f.committed(""))
		} else {
			for key, l := range f.Loans {
				if l.Wire != "" {
					rows[key] = fmt.Sprintf("%s:%s:%d:%d:%d", f.Debtors[l.Sublimit].Buyer, l.Status, l.PrincipalDue, l.feeDue(b.Today), l.WrittenOff)
				}
			}
		}
	case "debtor":
		facilityID, f := b.debtor(id)
		if f == nil {
			return missing, true
		}
		d := f.Debtors[id]
		rows[id] = fmt.Sprintf("%s:%s:%d:%d", facilityID, d.Buyer, d.Cap, f.committed(id))
	case "loan", "exposure":
		_, l := b.loan(id)
		if l == nil {
			return missing, true
		}
		if c.Op == "exposure" {
			if l.Wire == "" {
				return wire.Result{Code: "conflict"}, true
			}
			rows[id] = fmt.Sprintf("%d:%d:%d:%d:%d", l.PrincipalDue, l.feeDue(b.Today), l.ObservedPaid, l.Surplus, l.WrittenOff)
		} else {
			rows[id] = fmt.Sprintf("%s:%s:%s:%d:%d:%d:%d:%d:%d:%s", l.Sublimit, l.Invoice, l.Requester, l.Base, l.InitialPaid, l.Due, l.Margin, l.Rate, l.Maximum, l.Status)
			if c.Version != 1 {
				rows[id] += fmt.Sprintf(":%d:%s:%d", l.Principal, optional(l.Wire), l.Start)
			}
		}
	case "recovery":
		r, ok := b.Recoveries[id]
		if !ok {
			return missing, true
		}
		rows[id] = fmt.Sprintf("%s:%d:%s:%d:%d:%d:%d", r.Loan, r.Day, optional(r.Wire), r.Cash, r.Fee, r.Principal, r.Surplus)
	default:
		return wire.Result{}, false
	}
	return wire.Result{Code: "ok", Rows: rows}, true
}
