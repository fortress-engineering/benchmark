package reconciliation

type Close struct {
	Period                         int64
	Preparer                       string
	Statements, Corrections, Gross int64
	Status                         string
}

type Attestation interface {
	Audit(id, actor, mandate, site string, statements int64) string
}

func (r *Register) Propose(id, actor string) string {
	if r.Closes[id] != nil {
		return "duplicate"
	}
	if r.Pending != "" {
		return "pending"
	}
	close := &Close{Period: r.Period, Preparer: actor, Status: "proposed"}
	for _, s := range r.Statements {
		if s.Period != r.Period {
			continue
		}
		if s.Status != "verified" {
			return "incomplete"
		}
		close.Statements++
		close.Gross += s.Principal
	}
	if close.Statements == 0 {
		return "empty"
	}
	for _, ticket := range r.Tickets {
		if ticket.Period == r.Period {
			close.Corrections++
		}
	}
	r.Closes[id] = close
	r.Pending = id
	return ""
}

func (c *Close) require(status string) string {
	if c == nil {
		return "missing"
	}
	if c.Status != status {
		return "conflict"
	}
	return ""
}

func (r *Register) Abandon(id, actor string) string {
	c := r.Closes[id]
	if err := c.require("proposed"); err != "" {
		return err
	}
	if c.Preparer != actor {
		return "denied"
	}
	c.Status = "abandoned"
	r.Pending = ""
	return ""
}

func (r *Register) Seal(id, actor, mandate, site string, charter Attestation) string {
	c := r.Closes[id]
	if err := c.require("proposed"); err != "" {
		return err
	}
	if c.Preparer == actor {
		return "separation"
	}
	for _, s := range r.Statements {
		if s.Period == c.Period && s.Reconciler == actor {
			return "separation"
		}
	}
	if err := charter.Audit(id, actor, mandate, site, c.Statements); err != "" {
		return err
	}
	c.Status = "sealed"
	r.Period++
	r.Pending = ""
	return ""
}

func (r *Register) History(id string) (map[string]Proof, string) {
	c := r.Closes[id]
	if err := c.require("sealed"); err != "" {
		return nil, err
	}
	proofs := map[string]Proof{}
	for key, p := range r.Evidence {
		if r.Statements[p.Statement].Period == c.Period {
			proofs[key] = *p
		}
	}
	return proofs, ""
}
