package reconciliation

type attestation struct {
	Period                  int
	Preparer                string
	Statements, Corrections int
	Gross                   int64
	Status                  string
}

func (r *Register) propose(id, actor string) string {
	if r.Closes[id] != nil {
		return "duplicate"
	}
	if r.Pending != "" {
		return "pending"
	}
	proposal := &attestation{Period: r.Period, Preparer: actor, Status: "proposed"}
	for _, s := range r.Statements {
		if s.Period != r.Period {
			continue
		}
		if s.Status != "verified" {
			return "incomplete"
		}
		proposal.Statements++
		proposal.Gross += s.Settlement.Principal
	}
	if proposal.Statements == 0 {
		return "empty"
	}
	for _, t := range r.Tickets {
		if t.Period == r.Period {
			proposal.Corrections++
		}
	}
	r.Pending = id
	r.Closes[id] = proposal
	return ""
}

func (r *Register) abandon(id, actor string) string {
	a := r.Closes[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "proposed" {
		return "conflict"
	}
	if actor != a.Preparer {
		return "denied"
	}
	a.Status = "abandoned"
	r.Pending = ""
	return ""
}

type authorizeAudit func(count int) string

func (r *Register) seal(id, actor string, sign authorizeAudit) string {
	a := r.Closes[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "proposed" {
		return "conflict"
	}
	if actor == a.Preparer {
		return "separation"
	}
	for _, s := range r.Statements {
		if s.Period == a.Period && actor == s.Reconciler {
			return "separation"
		}
	}
	if code := sign(a.Statements); code != "" {
		return code
	}
	a.Status = "sealed"
	r.Period++
	r.Pending = ""
	return ""
}
