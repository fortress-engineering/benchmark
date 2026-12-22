package finance

import (
	"network/group/finance/domain"
	"network/group/finance/usecase"
	"network/wire"
)

func charterCommand(r *usecase.Registry, c wire.Command) wire.Result {
	switch c.Op {
	case "company":
		return outcome(r.Company(c.ID, c.Actor, c.Kind))
	case "branch":
		return outcome(r.Branch(c.ID, c.Ref, c.Actor, c.Amount))
	case "freeze":
		return outcome(r.Freeze(c.ID))
	case "thaw":
		return outcome(r.Thaw(c.ID))
	case "halt":
		return outcome(r.Halt(c.ID))
	case "resume":
		return outcome(r.Resume(c.ID))
	case "appoint":
		return outcome(r.Appoint(c.ID, c.Actor))
	case "cap":
		return outcome(r.Cap(c.ID, c.Amount))
	case "advance":
		return outcome(domain.Advance(&r.Today, c.Day))
	case "grant":
		return outcome(r.Grant(c.ID, c.Key, domain.Right{Unit: c.Ref, Holder: c.Actor, Role: c.Kind, Budget: c.Amount, Expiry: c.Day}))
	case "sponsor":
		return outcome(r.Sponsor(c.ID, c.Ref, c.Actor, c.Key, c.Amount, c.Day, c.Units))
	case "revoke":
		return outcome(r.Revoke(c.ID, c.Actor))
	case "upgrade":
		return outcome(r.Upgrade())
	case "sign":
		return outcome(r.Sign(c.Key, c.ID, domain.Signature{
			Mandate: c.Ref, Unit: c.Site, Holder: c.Actor, Role: c.Kind, Amount: c.Amount,
		}))
	case "firm":
		f := r.Companies[c.ID]
		if f == nil {
			return outcome(domain.Missing)
		}
		return row(c.ID, f.Owner, f.Currency, f.Status)
	case "unit":
		u := r.Units[c.ID]
		if u == nil {
			return outcome(domain.Missing)
		}
		return row(c.ID, u.Company, u.Supervisor, u.Ceiling, u.Status)
	case "permit":
		m := r.Mandates[c.ID]
		if m == nil {
			return outcome(domain.Missing)
		}
		return row(c.ID, m.Unit, m.Holder, m.Role, m.Budget, m.Expiry, m.Status, m.Spent)
	case "terms":
		terms, remaining, err := r.Terms(c.ID)
		if err != "" {
			return outcome(err)
		}
		return row(c.ID, terms.Parent, terms.MaxCount, terms.Count, remaining)
	case "generation":
		return row("schema", r.Generation, r.Today)
	case "receipt":
		s, ok := r.Receipts[c.Key+"/"+c.ID]
		if !ok {
			return outcome(domain.Missing)
		}
		return row(c.ID, s.Mandate, s.Unit, s.Holder, s.Role, s.Amount, s.SignedDay)
	case "audit":
		entries, err := r.Audit(c.ID)
		if err != "" {
			return outcome(err)
		}
		rows := make(map[string]string, len(entries))
		for key, s := range entries {
			rows[key] = value(s.Mandate, s.Amount, s.SignedDay)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "usage":
		u, err := r.Usage(c.ID)
		if err != "" {
			return outcome(err)
		}
		return row(c.ID, u.Actors, u.Total, u.Count)
	default:
		return outcome("unknown")
	}
}
