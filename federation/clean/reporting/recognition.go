package reporting

import (
	"network/group/reporting/domain"
	"network/group/reporting/usecase"
	"network/wire"
)

func recognitionCommand(r usecase.Recognition, c wire.Command) wire.Result {
	switch c.Op {
	case "book":
		return result(r.Book(c.ID, c.Ref, c.Actor))
	case "lock", "unlock", "owner":
		b := r.Books[c.ID]
		if b == nil {
			return result(domain.Missing)
		}
		if c.Op == "lock" {
			return result(b.Lock())
		}
		if c.Op == "unlock" {
			return result(b.Unlock())
		}
		return row(c.ID, b.Unit, b.Company, b.Controller, b.Status)
	case "advance":
		return result(r.Advance(c.Day))
	case "acquire":
		return result(r.Acquire(c.ID, c.Ref, c.Actor, domain.Source{Kind: c.Kind, Key: c.Key}))
	case "cancel":
		return result(r.Cancel(c.ID, c.Actor))
	case "origin":
		a := r.Agreements[c.ID]
		if a == nil {
			return result(domain.Missing)
		}
		return row(c.ID, a.Book, a.Kind, a.Key, a.Maker, a.Original, a.Status)
	case "split":
		return result(r.Split(c.ID, c.Ref, c.Kind, c.Amount, c.Day, c.Units))
	case "remove":
		return result(r.Remove(c.ID))
	case "submit":
		return result(r.Submit(c.ID))
	case "authorize":
		return result(r.Authorize(c.ID, c.Key, c.Actor))
	case "return":
		return result(r.Return(c.ID))
	case "deliver":
		return result(r.Deliver(c.ID, c.Day))
	case "line":
		l := r.Lines[c.ID]
		if l == nil {
			return result(domain.Missing)
		}
		values := []any{l.Agreement, l.Price, l.Start, l.End, l.Kind, l.Status, l.Allocation}
		if c.Version != 1 {
			values = append(values, l.Delivery)
		}
		return row(c.ID, values...)
	case "cut":
		return result(r.Cut(c.ID, c.Day))
	case "calculate":
		return result(r.Calculate(c.ID, c.Ref, c.Key))
	case "seal":
		return result(r.Seal(c.ID))
	case "abandon":
		return result(r.Abandon(c.ID))
	case "period":
		cut := r.Cuts[c.ID]
		if cut == nil {
			return result(domain.Missing)
		}
		return row(c.ID, cut.Day, cut.Status, len(cut.Included), len(cut.Entries))
	case "movement":
		m := r.Movements[c.ID]
		if m == nil {
			return result(domain.Missing)
		}
		return row(c.ID, m.Cut, m.Line, m.Delta, m.Target, m.Status)
	case "position":
		current, sealed, err := r.Position(c.ID)
		if err != "" {
			return result(err)
		}
		return row(c.ID, current, sealed, current-sealed)
	case "migrate":
		return result(r.Migrate())
	case "calendar":
		return row("schema", r.Schema, r.Today, r.Closed, r.OpenCut)
	case "propose", "reject", "apply", "offer", "revision", "roll":
		revisions, err := r.Revisions()
		if err != "" {
			return result(err)
		}
		return revisionCommand(revisions, c)
	default:
		return result("unknown")
	}
}

func revisionCommand(r usecase.Revisions, c wire.Command) wire.Result {
	switch c.Op {
	case "propose":
		return result(r.Propose(c.ID, c.Ref, c.Actor, c.Amount))
	case "reject":
		return result(r.Reject(c.ID, c.Actor))
	case "apply":
		return result(r.Apply(c.ID, c.Actor))
	case "offer":
		p := r.Proposals[c.ID]
		if p == nil {
			return result(domain.Missing)
		}
		return row(c.ID, p.Agreement, p.Actor, p.Amount, p.Revision, p.Status)
	case "revision":
		a := r.Agreements[c.ID]
		if a == nil {
			return result(domain.Missing)
		}
		return row(c.ID, a.Revision, a.Current, a.Original)
	case "roll":
		roll, err := r.Roll(c.ID)
		if err != "" {
			return result(err)
		}
		data := make(map[string]string, len(roll))
		for id, item := range roll {
			data[id] = fields(item.Book, item.Agreement, item.Line, item.Delta)
		}
		return rows(data)
	default:
		return result("unknown")
	}
}
