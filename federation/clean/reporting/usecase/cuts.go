package usecase

import "network/group/reporting/domain"

func (r Recognition) Cut(id string, day int) domain.Failure {
	if r.Cuts[id] != nil {
		return domain.Duplicate
	}
	if r.OpenCut != "" {
		return "pending"
	}
	if day <= r.Closed || day > r.Today {
		return domain.Invalid
	}
	included := make(map[string]bool)
	for key, a := range r.Agreements {
		if a.Status == "submitted" {
			return "pending"
		}
		if a.Status == "active" {
			included[key] = true
		}
	}
	r.Cuts[id] = &domain.Cut{Day: day, Status: "open", Included: included, Entries: make(map[string]string)}
	r.OpenCut = id
	return ""
}

func (r Recognition) Calculate(id, cut, line string) domain.Failure {
	if r.Movements[id] != nil {
		return domain.Duplicate
	}
	c := r.Cuts[cut]
	if c == nil {
		return domain.Missing
	}
	if c.Status != "open" {
		return domain.Conflict
	}
	l := r.Lines[line]
	if l == nil {
		return domain.Missing
	}
	if (l.Status != "live" && l.Status != "delivered") || !c.Included[l.Agreement] {
		return domain.Conflict
	}
	if _, exists := c.Entries[line]; exists {
		return domain.Duplicate
	}
	target := l.Target(c.Day)
	r.Movements[id] = &domain.Movement{Cut: cut, Line: line, Delta: target - l.Sealed, Target: target, Status: "provisional"}
	c.Entries[line] = id
	return ""
}

func (r Recognition) Seal(id string) domain.Failure {
	c := r.Cuts[id]
	if c == nil {
		return domain.Missing
	}
	if c.Status != "open" {
		return domain.Conflict
	}
	for key, l := range r.Lines {
		if c.Included[l.Agreement] && (l.Status == "live" || l.Status == "delivered") && c.Entries[key] == "" {
			return "incomplete"
		}
	}
	for line, entry := range c.Entries {
		m := r.Movements[entry]
		m.Status = "final"
		r.Lines[line].Sealed = m.Target
	}
	c.Status = "sealed"
	r.Closed, r.OpenCut = c.Day, ""
	return ""
}

func (r Recognition) Abandon(id string) domain.Failure {
	c := r.Cuts[id]
	if c == nil {
		return domain.Missing
	}
	if c.Status != "open" {
		return domain.Conflict
	}
	for _, entry := range c.Entries {
		r.Movements[entry].Status = "discarded"
	}
	c.Status = "abandoned"
	r.OpenCut = ""
	return ""
}

func (r Recognition) Migrate() domain.Failure {
	if r.Schema != 1 {
		return domain.Conflict
	}
	for _, a := range r.Agreements {
		a.Price = domain.Price{Current: a.Original, Revision: 1}
	}
	r.Schema = 2
	return ""
}

// Revisions is only available on a migrated journal.
type Revisions struct{ Recognition }

func (r Recognition) Revisions() (Revisions, domain.Failure) {
	if r.Schema != 2 {
		return Revisions{}, "upgrade"
	}
	return Revisions{r}, ""
}

func (r Revisions) Propose(id, agreement, actor string, amount int) domain.Failure {
	if r.Proposals[id] != nil {
		return domain.Duplicate
	}
	a := r.Agreements[agreement]
	if a == nil {
		return domain.Missing
	}
	if a.Status != "active" {
		return domain.Conflict
	}
	if actor == r.Books[a.Book].Controller {
		return "separation"
	}
	if !domain.Positive(amount) || amount >= a.Current {
		return domain.Invalid
	}
	r.Proposals[id] = &domain.Proposal{Agreement: agreement, Actor: actor, Amount: amount, Revision: a.Revision, Status: "proposed"}
	return ""
}

func (r Revisions) Reject(id, actor string) domain.Failure {
	p := r.Proposals[id]
	if p == nil {
		return domain.Missing
	}
	if p.Status != "proposed" {
		return domain.Conflict
	}
	if r.Books[r.Agreements[p.Agreement].Book].Controller != actor {
		return "denied"
	}
	p.Status = "rejected"
	return ""
}

func (r Revisions) Apply(id, actor string) domain.Failure {
	p := r.Proposals[id]
	if p == nil {
		return domain.Missing
	}
	if p.Status != "proposed" {
		return domain.Conflict
	}
	if r.OpenCut != "" {
		return "pending"
	}
	a := r.Agreements[p.Agreement]
	if r.Books[a.Book].Controller != actor {
		return "denied"
	}
	return p.Apply(a, r.obligations(p.Agreement))
}

func (r Revisions) Roll(id string) (map[string]domain.RollItem, domain.Failure) {
	c := r.Cuts[id]
	if c == nil {
		return nil, domain.Missing
	}
	if c.Status != "sealed" {
		return nil, domain.Conflict
	}
	roll := make(map[string]domain.RollItem, len(c.Entries))
	for line, entry := range c.Entries {
		agreement := r.Lines[line].Agreement
		roll[entry] = domain.RollItem{Book: r.Agreements[agreement].Book, Agreement: agreement, Line: line, Delta: r.Movements[entry].Delta}
	}
	return roll, ""
}
