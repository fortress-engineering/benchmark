package capital

import (
	"encoding/json"
	"fmt"

	"network/group/capital/internal/factor"
	"network/group/capital/internal/lending"
	"network/wire"
)

// Factor runs a single incoming command against the factor snapshot.
func Factor(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var book *lending.Book
	if previous == nil {
		book = lending.NewBook()
	} else if json.Unmarshal(previous, &book) != nil || book == nil || book.Today < 1 || book.Today > 365000 ||
		book.Facilities == nil || book.Sublimits == nil || book.Loans == nil || book.Recoveries == nil {
		panic("invalid factor snapshot")
	}

	office := factor.Office{Book: book, Peers: factorPeers{gateway{call}}}
	amount := int64(c.Amount)
	terms := lending.Terms{Limit: amount, Margin: int64(c.Units), Fee: int64(c.Tax)}
	var fail string
	switch c.Op {
	case "advance":
		fail = office.Advance(c.Day)
	case "line":
		fail = office.Line(c.ID, c.Site, c.Actor, terms)
	case "freeze", "thaw":
		fail = office.Freeze(c.ID, c.Op == "freeze")
	case "revise":
		fail = office.Revise(c.ID, terms)
	case "cap":
		fail = office.Cap(c.ID, c.Ref, c.Key, amount)
	case "adjust":
		fail = office.Adjust(c.ID, amount)
	case "application":
		fail = office.Apply(c.ID, c.Ref, c.Key, c.Actor)
	case "decline":
		fail = office.Decline(c.ID, c.Actor)
	case "withdraw":
		fail = office.Withdraw(c.ID, c.Actor)
	case "approve":
		fail = office.Approve(c.ID, c.Actor, c.Ref, amount)
	case "fund":
		fail = office.Fund(c.ID, c.Ref)
	case "collect":
		fail = office.Collect(c.ID, c.Ref)
	case "recourse":
		fail = office.Recourse(c.ID, c.Ref, c.Key)
	case "age":
		fail = office.Age(c.ID)
	case "contest":
		fail = office.Contest(c.ID, c.Actor)
	case "uphold":
		fail = office.Uphold(c.ID, c.Actor)
	case "writeoff":
		fail = office.WriteOff(c.ID, c.Actor)
	case "release":
		fail = office.Release(c.ID)
	default:
		return previous, factorView(office, c)
	}
	return commit(previous, book, fail)
}

func factorView(o factor.Office, c wire.Command) wire.Result {
	id := c.ID
	missing := wire.Result{Code: "missing"}
	switch c.Op {
	case "facility":
		f := o.Facilities[id]
		if f == nil {
			return missing
		}
		total, _ := o.Committed(id, "")
		return row(id, fmt.Sprintf("%s:%s:%s:%d:%d:%d:%s:%d", f.Unit, f.Company, f.Underwriter, f.Limit, f.Margin, f.Fee, f.Status, total))
	case "debtor":
		s := o.Sublimits[id]
		if s == nil {
			return missing
		}
		_, used := o.Committed(s.Facility, id)
		return row(id, fmt.Sprintf("%s:%s:%d:%d", s.Facility, s.Buyer, s.Cap, used))
	case "loan":
		l := o.Loans[id]
		if l == nil {
			return missing
		}
		value := fmt.Sprintf("%s:%s:%s:%d:%d:%d:%d:%d:%d:%s", l.Sublimit, l.Invoice, l.Requester, l.Base, l.InitialPaid, l.Due, l.Margin, l.Rate, l.Maximum, l.Status)
		if c.Version != 1 {
			value += fmt.Sprintf(":%d:%s:%d", l.Principal, identifier(l.Wire), l.Start)
		}
		return row(id, value)
	case "recovery":
		r := o.Recoveries[id]
		if r == nil {
			return missing
		}
		return row(id, fmt.Sprintf("%s:%d:%s:%d:%d:%d:%d", r.Loan, r.Day, identifier(r.Wire), r.Cash, r.Fee, r.Principal, r.Surplus))
	case "exposure":
		e, fail := o.Exposure(id)
		if fail != "" {
			return wire.Result{Code: fail}
		}
		return row(id, fmt.Sprintf("%d:%d:%d:%d:%d", e.Principal, e.Fee, e.ObservedPaid, e.Surplus, e.WrittenOff))
	case "portfolio":
		positions, fail := o.Portfolio(id)
		if fail != "" {
			return wire.Result{Code: fail}
		}
		rows := map[string]string{}
		for k, p := range positions {
			rows[k] = fmt.Sprintf("%s:%s:%d:%d:%d", p.Buyer, p.Status, p.Principal, p.Fee, p.WrittenOff)
		}
		return wire.Result{Code: "ok", Rows: rows}
	default:
		return wire.Result{Code: "unknown"}
	}
}
