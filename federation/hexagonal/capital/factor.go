package capital

import (
	"network/group/capital/internal/factoring"
	"network/wire"
)

// Factor handles a single command against the receivables financing book.
func Factor(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return handle(previous, "factor/v1", factoring.New, func(b *factoring.Book) wire.Result {
		return finance(b, c, peers{call})
	})
}

func finance(b *factoring.Book, c wire.Command, p peers) wire.Result {
	id := c.ID
	terms := factoring.Terms{Limit: int64(c.Amount), Margin: int64(c.Units), Fee: int64(c.Tax)}
	switch c.Op {
	case "advance":
		return reply(b.Advance(int64(c.Day)))
	case "line":
		return reply(b.Line(id, c.Site, c.Actor, terms, p))
	case "freeze":
		return reply(b.Facilities[id].Freeze())
	case "thaw":
		return reply(b.Facilities[id].Thaw())
	case "revise":
		return reply(b.Revise(id, terms))
	case "cap":
		return reply(b.Cap(id, c.Ref, c.Key, int64(c.Amount)))
	case "adjust":
		return reply(b.Adjust(id, int64(c.Amount)))
	case "application":
		return reply(b.Apply(id, c.Ref, c.Key, c.Actor, p))
	case "decline":
		return reply(b.Decline(id, c.Actor))
	case "withdraw":
		return reply(b.Loans[id].Withdraw(c.Actor))
	case "approve":
		return reply(b.Approve(id, c.Actor, c.Ref, int64(c.Amount), p))
	case "fund":
		return reply(b.Fund(id, c.Ref, p))
	case "collect":
		return reply(b.Collect(id, c.Ref, p))
	case "recourse":
		return reply(b.Recourse(id, c.Ref, c.Key, p))
	case "age":
		return reply(b.Age(id))
	case "contest":
		return reply(b.Loans[id].Contest(c.Actor))
	case "uphold":
		return reply(b.Uphold(id, c.Actor))
	case "writeoff":
		return reply(b.WriteOff(id, c.Actor))
	case "release":
		return reply(b.Loans[id].Release())
	default:
		return financingView(b, c)
	}
}

func financingView(b *factoring.Book, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "facility":
		f := b.Facilities[id]
		if f == nil {
			return reply("missing")
		}
		return one(id, f.Unit, f.Company, f.Underwriter, f.Limit, f.Margin, f.Fee, f.Status, b.Committed(id, ""))
	case "debtor":
		s := b.Caps[id]
		if s == nil {
			return reply("missing")
		}
		return one(id, s.Facility, s.Buyer, s.Cap, b.Committed(s.Facility, id))
	case "loan":
		l := b.Loans[id]
		if l == nil {
			return reply("missing")
		}
		values := []any{l.Sublimit, l.Invoice, l.Requester, l.Base, l.InitialPaid, l.Due, l.Margin, l.Rate, l.Maximum, l.Status}
		if c.Version != 1 {
			values = append(values, l.Principal, l.Wire, l.Start)
		}
		return one(id, values...)
	case "recovery":
		r, ok := b.Recoveries[id]
		if !ok {
			return reply("missing")
		}
		return one(id, r.Loan, r.Day, r.Wire, r.Cash, r.Fee, r.Principal, r.Surplus)
	case "exposure":
		l := b.Loans[id]
		if l == nil {
			return reply("missing")
		}
		if !l.Funded() {
			return reply("conflict")
		}
		return one(id, l.PrincipalDue, l.FeeDue(b.Today), l.ObservedPaid, l.Surplus, l.WrittenOff)
	case "portfolio":
		if b.Facilities[id] == nil {
			return reply("missing")
		}
		rows := map[string]string{}
		for key, pos := range b.Portfolio(id) {
			rows[key] = row(pos.Buyer, pos.Status, pos.Principal, pos.Fee, pos.Loss)
		}
		return wire.Result{Code: "ok", Rows: rows}
	default:
		return reply("unknown")
	}
}
