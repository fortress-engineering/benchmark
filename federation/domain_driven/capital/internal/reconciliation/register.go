package reconciliation

// Register protects uniqueness across periods and organizations. Evidence
// stays under its original statement even when a correction is referred.
type Register struct {
	Today, Period int
	Pending       string
	Statements    map[string]*statement
	Tickets       map[string]ticket
	Closes        map[string]*attestation
}

type ticket struct {
	Evidence, Actor string
	Period          int
}

func NewRegister() *Register {
	return &Register{Today: 1, Period: 1, Statements: map[string]*statement{}, Tickets: map[string]ticket{}, Closes: map[string]*attestation{}}
}

func (r *Register) proof(id string) (string, *proof) {
	for wire, s := range r.Statements {
		if p := s.Evidence[id]; p != nil {
			return wire, p
		}
	}
	return "", nil
}

func (r *Register) investigation(id string) (string, *investigation) {
	for wire, s := range r.Statements {
		if i := s.Cases[id]; i != nil {
			return wire, i
		}
	}
	return "", nil
}

func (r *Register) used(kind, key string) bool {
	for _, s := range r.Statements {
		for _, p := range s.Evidence {
			if p.Kind == kind && p.Key == key {
				return true
			}
		}
	}
	return false
}

type receiptSource interface {
	finalSettlement(id string) (settlement, string)
	posting(kind, key string) (posting, string)
}

func (r *Register) receive(wire, reconciler string, source receiptSource) string {
	if r.Statements[wire] != nil {
		return "duplicate"
	}
	if r.Pending != "" {
		return "pending"
	}
	cash, code := source.finalSettlement(wire)
	if code != "" {
		return code
	}
	r.Statements[wire] = &statement{Period: r.Period, Settlement: cash, Reconciler: reconciler, Status: "unmatched", Evidence: map[string]*proof{}, Cases: map[string]*investigation{}}
	return ""
}

func (r *Register) record(id, wire, actor, kind, key string, source receiptSource) string {
	if _, p := r.proof(id); p != nil {
		return "duplicate"
	}
	s := r.Statements[wire]
	if s == nil {
		return "missing"
	}
	if code := s.admit(actor, kind); code != "" {
		return code
	}
	if r.used(kind, key) {
		return "duplicate"
	}
	use, code := source.posting(kind, key)
	if code != "" {
		return code
	}
	if use.Wire != wire {
		return "mismatch"
	}
	s.attach(id, kind, key, use.Amount)
	return ""
}

func (r *Register) refer(id, actor, ticketID string) string {
	wire, p := r.proof(id)
	if p == nil {
		return "missing"
	}
	if p.Status != "rejected" {
		return "conflict"
	}
	s := r.Statements[wire]
	if actor == p.Reviewer || actor == s.Reconciler {
		return "separation"
	}
	if _, ok := r.Tickets[ticketID]; ok {
		return "duplicate"
	}
	r.Tickets[ticketID] = ticket{Evidence: id, Actor: actor, Period: s.Period}
	p.Status = "referred"
	return ""
}
