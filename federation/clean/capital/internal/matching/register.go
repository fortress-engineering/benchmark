// Package matching owns allocation, separation of duties and period totals.
package matching

type Statement struct {
	Period                    int
	Facility                  string
	Principal                 int64
	Maker, Reconciler, Status string
}

func (s Statement) Participant(actor string) bool {
	return actor == s.Maker || actor == s.Reconciler
}

type Evidence struct {
	Statement, Kind, Key string
	Amount               int64
	Status, Reviewer     string
}

type Investigation struct {
	Statement, Investigator, Previous string
	Deadline                          int
	Status                            string
}

func (i Investigation) Active() bool { return i.Status == "open" || i.Status == "escalated" }

type Ticket struct {
	Evidence, Actor string
	Period          int
}

type Close struct {
	Period                  int
	Preparer                string
	Statements, Corrections int
	Gross                   int64
	Status                  string
}

type Register struct {
	Period, Today int
	Pending       string
	Statements    map[string]*Statement
	Proofs        map[string]*Evidence
	Cases         map[string]*Investigation
	Tickets       map[string]*Ticket
	Closes        map[string]*Close
}

func NewRegister() *Register {
	return &Register{
		Period: 1, Today: 1,
		Statements: map[string]*Statement{}, Proofs: map[string]*Evidence{},
		Cases: map[string]*Investigation{}, Tickets: map[string]*Ticket{}, Closes: map[string]*Close{},
	}
}

func (r *Register) Recorded(kind, key string) bool {
	for _, proof := range r.Proofs {
		if proof.Kind == kind && proof.Key == key {
			return true
		}
	}
	return false
}

type Allocation struct {
	Accepted          int
	Applied, Variance int64
}

func (a Allocation) Status() string {
	switch {
	case a.Accepted == 0:
		return "unmatched"
	case a.Accepted == 1 && a.Variance == 0:
		return "matched"
	default:
		return "flagged"
	}
}

// Recompute from the original observations. Rejecting a use leaves an audit
// record in this book even after the correction ticket has been assigned.
func (r *Register) Allocation(id string) Allocation {
	var a Allocation
	for _, proof := range r.Proofs {
		if proof.Statement == id && proof.Status == "accepted" {
			a.Accepted++
			a.Applied += proof.Amount
		}
	}
	a.Variance = a.Applied - r.Statements[id].Principal
	return a
}

func (r *Register) Investigator(id, actor string) bool {
	for _, c := range r.Cases {
		if c.Statement == id && (c.Investigator == actor || c.Previous == actor) {
			return true
		}
	}
	return false
}

func (r *Register) NeedsRemedy(id string) bool {
	for _, proof := range r.Proofs {
		if proof.Statement == id && proof.Status == "rejected" {
			return true
		}
	}
	return false
}

func (r *Register) Summarize(preparer string) (*Close, string) {
	report := &Close{Period: r.Period, Preparer: preparer, Status: "proposed"}
	for _, s := range r.Statements {
		if s.Period != report.Period {
			continue
		}
		if s.Status != "verified" {
			return nil, "incomplete"
		}
		report.Statements++
		report.Gross += s.Principal
	}
	if report.Statements == 0 {
		return nil, "empty"
	}
	for _, t := range r.Tickets {
		if t.Period == report.Period {
			report.Corrections++
		}
	}
	return report, ""
}
