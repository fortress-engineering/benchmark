package control

import "network/group/capital/internal/matching"

func (o Office) Advance(day int) string {
	if day <= o.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	o.Today = day
	return ""
}

func (o Office) Open(id, statement, actor string, days int) string {
	if o.Cases[id] != nil {
		return "duplicate"
	}
	s := o.Statements[statement]
	if s == nil {
		return "missing"
	}
	if s.Status != "flagged" && s.Status != "unmatched" {
		return "conflict"
	}
	if s.Participant(actor) {
		return "separation"
	}
	if days < 1 || days > 30 {
		return "invalid"
	}
	o.Cases[id] = &matching.Investigation{
		Statement: statement, Investigator: actor, Deadline: o.Today + days, Status: "open",
	}
	s.Status = "investigating"
	return ""
}

func (o Office) Escalate(id, actor string) string {
	c := o.Cases[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "open" {
		return "conflict"
	}
	if o.Today <= c.Deadline {
		return "early"
	}
	if actor == c.Investigator || o.Statements[c.Statement].Participant(actor) {
		return "separation"
	}
	c.Previous = c.Investigator
	c.Status, c.Investigator = "escalated", actor
	return ""
}

func (o Office) assigned(id, actor string) (*matching.Investigation, string) {
	c := o.Cases[id]
	if c == nil {
		return nil, "missing"
	}
	if !c.Active() {
		return nil, "conflict"
	}
	if actor != c.Investigator {
		return nil, "denied"
	}
	return c, ""
}

func (o Office) Reject(id, evidence, actor string) string {
	c, fail := o.assigned(id, actor)
	if fail != "" {
		return fail
	}
	proof := o.Proofs[evidence]
	if proof == nil {
		return "missing"
	}
	if proof.Status != "accepted" {
		return "conflict"
	}
	if proof.Statement != c.Statement {
		return "mismatch"
	}
	proof.Status, proof.Reviewer = "rejected", actor
	return ""
}

func (o Office) Resolve(id, actor string) string {
	c, fail := o.assigned(id, actor)
	if fail != "" {
		return fail
	}
	if o.Allocation(c.Statement).Status() != "matched" {
		return "variance"
	}
	c.Status = "resolved"
	o.Statements[c.Statement].Status = "matched"
	return ""
}

func (o Office) Action(evidence, actor, ticket string) string {
	proof := o.Proofs[evidence]
	if proof == nil {
		return "missing"
	}
	if proof.Status != "rejected" {
		return "conflict"
	}
	s := o.Statements[proof.Statement]
	if actor == proof.Reviewer || actor == s.Reconciler {
		return "separation"
	}
	if o.Tickets[ticket] != nil {
		return "duplicate"
	}
	o.Tickets[ticket] = &matching.Ticket{Evidence: evidence, Actor: actor, Period: s.Period}
	proof.Status = "referred"
	return ""
}

type Assignment struct {
	Statement          string
	Deadline, LateDays int
}

func (o Office) Queue() map[string]Assignment {
	queue := map[string]Assignment{}
	for id, c := range o.Cases {
		if c.Active() {
			queue[id] = Assignment{Statement: c.Statement, Deadline: c.Deadline, LateDays: max(0, o.Today-c.Deadline)}
		}
	}
	return queue
}
