package application

import "network/internal/domain"

type FactReader interface {
	Fact(kind, ref string) (domain.SourceFact, domain.Fault)
}

func (a *Accounting) review(c Command, facts FactReader) domain.Fault {
	j := a.Journals[c.ID]
	if j == nil {
		return missing
	}
	switch c.Op {
	case "void":
		return j.Void(c.Actor)
	case "submit":
		return j.Submit(c.Actor, a.Mandates)
	case "approve":
		return j.Approve(c.Actor, a.Mandates, a.Centers[j.Center], a.Chart, &a.Current)
	case "attach":
		return a.attach(j, domain.Recognition{Kind: c.Kind, Reference: c.Ref}, facts)
	default:
		return unknown
	}
}

func (a *Accounting) attach(j *domain.Journal, source domain.Recognition, facts FactReader) domain.Fault {
	if j.Status != "submitted" || j.Reason != "ordinary" || j.Source.Kind != "" {
		return domain.Conflict
	}
	namespace := source.Namespace()
	if namespace == "" {
		return domain.Invalid
	}
	for _, other := range a.Journals {
		if other.Source.Reference == source.Reference && other.Source.Namespace() == namespace {
			return duplicate
		}
	}
	fact, f := facts.Fact(source.Kind, source.Reference)
	if f != "" {
		return f
	}
	return j.Recognize(source, fact)
}

func (a *Accounting) closePeriod(day int, actor string) domain.Fault {
	if day != a.Period {
		return "stale"
	}
	if !a.Mandates.Allows(actor, "audit", day) {
		return domain.Forbidden
	}
	participated := false
	for _, j := range a.Journals {
		if j.Period != day {
			continue
		}
		if j.Status == "draft" || j.Status == "submitted" {
			return "pending"
		}
		if j.Status == "posted" && (actor == j.Preparer || actor == j.Approver) {
			participated = true
		}
	}
	if participated {
		return domain.Forbidden
	}
	a.Current.Auditor = actor
	a.Closed[day] = a.Current
	a.Current = domain.Income{}
	for _, center := range a.Centers {
		center.Spent, center.Limit = 0, 0
	}
	a.Period++
	return ""
}
