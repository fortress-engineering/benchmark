package reconciliation

type Investigation struct {
	Statement, Original, Investigator, Status string
	Deadline                                  int64
}

type Ticket struct {
	Evidence, Actor string
	Period          int64
}

func (r *Register) Advance(day int64) string {
	if day <= r.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	r.Today = day
	return ""
}

func (r *Register) Open(id, statement, actor string, days int64) string {
	if r.Cases[id] != nil {
		return "duplicate"
	}
	s := r.Statements[statement]
	if err := s.require("flagged", "unmatched"); err != "" {
		return err
	}
	if actor == s.Maker || actor == s.Reconciler {
		return "separation"
	}
	if days < 1 || days > 30 {
		return "invalid"
	}
	r.Cases[id] = &Investigation{Statement: statement, Original: actor, Investigator: actor, Status: "open", Deadline: r.Today + days}
	s.Status = "investigating"
	return ""
}

func (r *Register) Escalate(id, actor string) string {
	c := r.Cases[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "open" {
		return "conflict"
	}
	if r.Today <= c.Deadline {
		return "early"
	}
	s := r.Statements[c.Statement]
	if actor == s.Maker || actor == s.Reconciler || actor == c.Investigator {
		return "separation"
	}
	c.Investigator = actor
	c.Status = "escalated"
	return ""
}

func (c *Investigation) active() bool { return c.Status == "open" || c.Status == "escalated" }

func (c *Investigation) assigned(actor string) string {
	if c == nil {
		return "missing"
	}
	if !c.active() {
		return "conflict"
	}
	if c.Investigator != actor {
		return "denied"
	}
	return ""
}

func (r *Register) Reject(id, evidence, actor string) string {
	c := r.Cases[id]
	if err := c.assigned(actor); err != "" {
		return err
	}
	p := r.Evidence[evidence]
	if p == nil {
		return "missing"
	}
	if p.Status != "accepted" {
		return "conflict"
	}
	if p.Statement != c.Statement {
		return "mismatch"
	}
	p.Reviewer = actor
	p.Status = "rejected"
	return ""
}

func (r *Register) Resolve(id, actor string) string {
	c := r.Cases[id]
	if err := c.assigned(actor); err != "" {
		return err
	}
	if !r.Allocation(c.Statement).matched() {
		return "variance"
	}
	c.Status = "resolved"
	r.Statements[c.Statement].Status = "matched"
	return ""
}

func (r *Register) Refer(id, actor, ticket string) string {
	p := r.Evidence[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "rejected" {
		return "conflict"
	}
	s := r.Statements[p.Statement]
	if actor == p.Reviewer || actor == s.Reconciler {
		return "separation"
	}
	if _, ok := r.Tickets[ticket]; ok {
		return "duplicate"
	}
	r.Tickets[ticket] = Ticket{Evidence: id, Actor: actor, Period: s.Period}
	p.Status = "referred"
	return ""
}

type Assignment struct {
	Statement          string
	Deadline, LateDays int64
}

func (r *Register) Queue() map[string]Assignment {
	queue := map[string]Assignment{}
	for id, c := range r.Cases {
		if c.active() {
			queue[id] = Assignment{c.Statement, c.Deadline, max(0, r.Today-c.Deadline)}
		}
	}
	return queue
}
