package application

import "network/internal/domain"

func (a *Accounting) startJournal(c Command) domain.Fault {
	if a.Journals[c.ID] != nil {
		return duplicate
	}
	if a.Centers[c.Ref] == nil {
		return missing
	}
	if c.Day != a.Period {
		return "stale"
	}
	if !a.Mandates.Allows(c.Actor, "prepare", a.Period) {
		return domain.Forbidden
	}
	a.Journals[c.ID] = domain.NewJournal(c.Ref, c.Actor, a.Period)
	return ""
}

func (a *Accounting) weight(c LedgerCommand) domain.Fault {
	if a.WeightIDs[c.ID] {
		return duplicate
	}
	if _, f := a.Chart.Lookup(c.Key, false); f != "" {
		return f
	}
	w := a.Templates[c.Ref]
	if f := w.Validate(c.Key, c.Units); f != "" {
		return f
	}
	if w == nil {
		w = make(domain.Weights)
		a.Templates[c.Ref] = w
	}
	w[c.Key] = c.Units
	a.WeightIDs[c.ID] = true
	return ""
}

func (a *Accounting) indexLines(id string, j *domain.Journal) {
	for key := range j.Lines {
		a.LineOwners[key] = id
	}
}

func (a *Accounting) addLines(c LedgerCommand) domain.Fault {
	if c.Op == "line" && a.LineOwners[c.ID] != "" || c.Op == "distribute" && a.Splits[c.ID] != nil {
		return duplicate
	}
	j := a.Journals[c.Ref]
	if j == nil {
		return missing
	}
	if j.Status != "draft" {
		return domain.Conflict
	}
	if c.Op == "line" {
		if _, f := a.Chart.Lookup(c.Key, false); f != "" {
			return f
		}
		if f := j.AddLine(c.ID, c.Key, c.Amount); f != "" {
			return f
		}
	} else {
		weights := a.Templates[c.Key]
		if weights == nil {
			return missing
		}
		shares, f := weights.Split(c.Amount)
		if f != "" {
			return f
		}
		if f = j.Distribute(c.ID, shares); f != "" {
			return f
		}
		a.Splits[c.ID] = shares
	}
	a.indexLines(c.Ref, j)
	return ""
}

func (a *Accounting) adjust(c Command) domain.Fault {
	if a.Journals[c.ID] != nil {
		return duplicate
	}
	j := a.Journals[c.Ref]
	if j == nil {
		return missing
	}
	if j.Status != "posted" || j.Reason != "ordinary" {
		return domain.Conflict
	}
	if j.Period == a.Period {
		return "open"
	}
	reverse := c.Op == "reverse"
	if reverse {
		for _, other := range a.Journals {
			if other.Original == c.Ref && other.Reason == "reversal" && other.Status != "void" {
				return duplicate
			}
		}
	}
	if !a.Mandates.Allows(c.Actor, "prepare", a.Period) || c.Actor == j.Approver {
		return domain.Forbidden
	}
	adjustment := j.Adjustment(c.ID, c.Ref, c.Actor, a.Period, reverse)
	a.Journals[c.ID] = adjustment
	a.indexLines(c.ID, adjustment)
	return ""
}
