package application

import "network/internal/domain"

type LedgerCommand struct {
	Command
	Key string
}

type Accounting struct {
	Period     int
	Chart      domain.Chart
	Centers    map[string]*domain.Center
	Mandates   domain.Mandates
	Journals   map[string]*domain.Journal
	LineOwners map[string]string
	WeightIDs  map[string]bool
	Templates  map[string]domain.Weights
	Splits     map[string]map[string]int
	Current    domain.Income
	Closed     map[int]domain.Income
}

func NewAccounting() *Accounting {
	return &Accounting{
		Period:     1,
		Chart:      make(domain.Chart),
		Centers:    make(map[string]*domain.Center),
		Mandates:   make(domain.Mandates),
		Journals:   make(map[string]*domain.Journal),
		LineOwners: make(map[string]string),
		WeightIDs:  make(map[string]bool),
		Templates:  make(map[string]domain.Weights),
		Splits:     make(map[string]map[string]int),
		Closed:     make(map[int]domain.Income),
	}
}

func (a *Accounting) Handle(c LedgerCommand, facts FactReader) Result {
	switch c.Op {
	case "group":
		return outcome(a.Chart.AddGroup(c.ID, c.Kind, c.Ref, a.Period))
	case "account":
		return outcome(a.Chart.AddAccount(c.ID, c.Ref, a.Period))
	case "freeze", "restore":
		return outcome(a.Chart.SetFrozen(c.ID, c.Op == "freeze"))
	case "grant":
		return outcome(a.Mandates.Grant(c.ID, c.Ref, c.Kind, c.Day, a.Period))
	case "revoke":
		return outcome(a.Mandates.Revoke(c.ID))
	case "center":
		if a.Centers[c.ID] != nil {
			return outcome(duplicate)
		}
		a.Centers[c.ID] = &domain.Center{Manager: c.Actor}
		return Result{}
	case "budget":
		center := a.Centers[c.ID]
		if center == nil {
			return outcome(missing)
		}
		if c.Day != a.Period {
			return outcome("stale")
		}
		return outcome(center.Budget(c.Actor, c.Amount))
	case "journal":
		return outcome(a.startJournal(c.Command))
	case "line", "distribute":
		return outcome(a.addLines(c))
	case "weights":
		return outcome(a.weight(c))
	case "redact":
		j := a.Journals[a.LineOwners[c.ID]]
		if j == nil {
			return outcome(missing)
		}
		return outcome(j.Redact(c.ID))
	case "submit", "void", "approve", "attach":
		return outcome(a.review(c.Command, facts))
	case "reverse", "correction":
		return outcome(a.adjust(c.Command))
	case "close":
		return outcome(a.closePeriod(c.Day, c.Actor))
	default:
		return a.accountingQuery(c.Command)
	}
}
