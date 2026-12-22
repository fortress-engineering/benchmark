package application

import "network/internal/domain"

type Allowance struct {
	Period int
	domain.Center
}

type LineDetail struct {
	Journal string
	domain.JournalLine
}

type AdjustmentChain map[string]*domain.Journal

func (a *Accounting) accountingQuery(c Command) Result {
	id := c.ID
	switch c.Op {
	case "allowance":
		center := a.Centers[id]
		if center == nil {
			return outcome(missing)
		}
		return Result{Key: id, View: Allowance{a.Period, *center}}
	case "split":
		if a.Splits[id] == nil {
			return outcome(missing)
		}
		return Result{View: a.Splits[id]}
	case "detail":
		owner := a.LineOwners[id]
		if owner == "" {
			return outcome(missing)
		}
		return Result{Key: id, View: LineDetail{owner, *a.Journals[owner].Lines[id]}}
	case "status":
		return read(id, a.Journals[id])
	case "preview", "source", "chain":
		j := a.Journals[id]
		if j == nil {
			return outcome(missing)
		}
		if c.Op == "preview" {
			return Result{View: j.Preview()}
		}
		if c.Op == "source" {
			return read(id, &j.Source)
		}
		if j.Reason != "ordinary" {
			return outcome(domain.Conflict)
		}
		chain := make(AdjustmentChain)
		for key, entry := range a.Journals {
			if entry.Original == id && entry.Status == "posted" {
				chain[key] = entry
			}
		}
		return Result{View: chain}
	case "income":
		income, ok := a.Closed[c.Day]
		if !ok {
			return outcome(missing)
		}
		return Result{View: IncomeReport{c.Day, income}}
	case "trial", "historical":
		period := a.Period
		if c.Op == "historical" {
			if _, ok := a.Closed[c.Day]; !ok {
				return outcome(missing)
			}
			period = c.Day
		}
		account := a.Chart[id]
		if account == nil || account.Created > period {
			return outcome(missing)
		}
		return Result{Key: id, View: account.TrialFor(period)}
	default:
		return outcome(unknown)
	}
}

type IncomeReport struct {
	Day int
	domain.Income
}
