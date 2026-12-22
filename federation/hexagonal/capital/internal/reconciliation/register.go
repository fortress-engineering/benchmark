// Package reconciliation maintains an independent view of treasury cash
// and the operational receipts posted against it.
package reconciliation

type Register struct {
	Period, Today int64
	Pending       string
	Statements    map[string]*Statement
	Evidence      map[string]*Proof
	Cases         map[string]*Investigation
	Tickets       map[string]Ticket
	Closes        map[string]*Close
}

func New() *Register {
	return &Register{Period: 1, Today: 1, Statements: map[string]*Statement{}, Evidence: map[string]*Proof{}, Cases: map[string]*Investigation{}, Tickets: map[string]Ticket{}, Closes: map[string]*Close{}}
}

type Settlement struct {
	Facility, Maker string
	Principal       int64
	Final           bool
}

type Statement struct {
	Period int64
	Settlement
	Reconciler, Status string
}

type Proof struct {
	Statement, Kind, Key string
	Amount               int64
	Status, Reviewer     string
}

type Treasury interface {
	Settlement(id string) (Settlement, string)
}

type Posting struct {
	Wire   string
	Amount int64
	Paid   bool
}

type Sources interface {
	Payroll(id string) (Posting, string)
	Duty(id string) (Posting, string)
	Advance(id string) (Posting, string)
	Recourse(id string) (Posting, string)
}

func (r *Register) Import(id, actor string, treasury Treasury) string {
	if r.Statements[id] != nil {
		return "duplicate"
	}
	if r.Pending != "" {
		return "pending"
	}
	settlement, err := treasury.Settlement(id)
	if err != "" {
		return err
	}
	if !settlement.Final {
		return "waiting"
	}
	r.Statements[id] = &Statement{Period: r.Period, Settlement: settlement, Reconciler: actor, Status: "unmatched"}
	return ""
}

func (s *Statement) require(states ...string) string {
	if s == nil {
		return "missing"
	}
	for _, state := range states {
		if s.Status == state {
			return ""
		}
	}
	return "conflict"
}

type Allocation struct{ Count, Applied, Variance int64 }

func (a Allocation) matched() bool { return a.Count == 1 && a.Variance == 0 }

func (r *Register) Allocation(id string) Allocation {
	var a Allocation
	for _, p := range r.Evidence {
		if p.Statement == id && p.Status == "accepted" {
			a.Count++
			a.Applied += p.Amount
		}
	}
	a.Variance = a.Applied - r.Statements[id].Principal
	return a
}

func (r *Register) Record(id, statement, kind, key, actor string, sources Sources) string {
	if r.Evidence[id] != nil {
		return "duplicate"
	}
	s := r.Statements[statement]
	if err := s.require("unmatched", "matched", "flagged", "investigating"); err != "" {
		return err
	}
	if actor != s.Reconciler {
		return "denied"
	}
	var fetch func(string) (Posting, string)
	switch kind {
	case "payroll":
		fetch = sources.Payroll
	case "duty":
		fetch = sources.Duty
	case "advance":
		fetch = sources.Advance
	case "recourse":
		fetch = sources.Recourse
	default:
		return "invalid"
	}
	for _, p := range r.Evidence {
		if p.Kind == kind && p.Key == key {
			return "duplicate"
		}
	}
	posting, err := fetch(key)
	if err != "" {
		return err
	}
	if kind == "payroll" && !posting.Paid || kind == "advance" && posting.Wire == "" {
		return "waiting"
	}
	if posting.Wire != statement {
		return "mismatch"
	}
	r.Evidence[id] = &Proof{Statement: statement, Kind: kind, Key: key, Amount: posting.Amount, Status: "accepted"}
	if s.Status != "investigating" {
		s.Status = "flagged"
		if r.Allocation(statement).matched() {
			s.Status = "matched"
		}
	}
	return ""
}

func (r *Register) Approve(id, actor string) string {
	s := r.Statements[id]
	if err := s.require("matched"); err != "" {
		return err
	}
	if s.Maker == actor || s.Reconciler == actor {
		return "separation"
	}
	for _, investigation := range r.Cases {
		if investigation.Statement == id && (actor == investigation.Original || actor == investigation.Investigator) {
			return "separation"
		}
	}
	for _, p := range r.Evidence {
		if p.Statement == id && p.Status == "rejected" {
			return "remedy"
		}
	}
	s.Status = "verified"
	return ""
}
