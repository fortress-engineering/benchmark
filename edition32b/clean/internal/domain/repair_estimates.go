package domain

type Ticket struct {
	Device, Owner, Site, Recall, Status, Technician, Visit string
	Opened, ClosedDay, Labor                               int
	Covered                                                bool
	Lines                                                  []string
	Agreed                                                 *Estimate
	Paid                                                   int
	Claim                                                  string
}

func (d *Device) Open(id, serial, site, recall string, today int, p Policy) *Ticket {
	d.OpenTicket = id
	return &Ticket{Device: serial, Owner: d.Owner, Site: site, Opened: today, Recall: recall, Status: "open",
		Covered: recall != "" || (today <= d.Expiry && d.Claims < p.MaxClaims)}
}

func (t *Ticket) Diagnose(kind, actor string, labor int) Fault {
	if t.Status != "open" {
		return Conflict
	}
	if t.Owner == actor {
		return Forbidden
	}
	if (kind != "wear" && kind != "damage" && kind != "failure") || !serviceQuantity(labor) {
		return Invalid
	}
	if kind == "damage" && t.Recall == "" {
		t.Covered = false
	}
	t.Technician, t.Labor, t.Status = actor, labor, "estimated"
	return ""
}

func (t *Ticket) Cancel(actor string, d *Device) Fault {
	if t.Status != "open" && t.Status != "estimated" {
		return Conflict
	}
	if t.Owner != actor {
		return Forbidden
	}
	t.Status, d.OpenTicket = "cancelled", ""
	return ""
}

type Component struct {
	Ticket, SKU, Status string
	Units, Price        int
}

func (t *Ticket) Quote(id string, part *Component) Fault {
	if t.Status != "estimated" {
		return Conflict
	}
	if part.Units < 1 || part.Units > 10000 || part.Price < 1 || part.Price > 100000 {
		return Invalid
	}
	if len(t.Lines) >= 20 {
		return "limit"
	}
	part.Status = "quoted"
	t.Lines = append(t.Lines, id)
	return ""
}

func (p *Component) Withdraw(t Ticket) Fault {
	if p.Status != "quoted" || t.Status != "estimated" {
		return Conflict
	}
	p.Status = "withdrawn"
	return ""
}

type Estimate struct{ Total, Benefit int }

func (e Estimate) Due() int { return e.Total - e.Benefit }

// Consent fixes the cost split. A subsequent repair can exhaust the device
// allowance without changing the economics of this ticket.
func (t Ticket) Estimate(parts map[string]*Component, remaining, deductible int) (*Estimate, Fault) {
	if t.Agreed != nil {
		return t.Agreed, ""
	}
	if t.Status != "estimated" {
		return nil, Conflict
	}
	e := &Estimate{Total: t.Labor}
	for _, id := range t.Lines {
		p := parts[id]
		if p.Status != "withdrawn" {
			e.Total += p.Units * p.Price
		}
	}
	if t.Recall != "" {
		e.Benefit = e.Total
	} else if t.Covered {
		e.Benefit = min(remaining, max(0, e.Total-deductible))
	}
	return e, ""
}

func (t *Ticket) Consent(actor string, amount int, e *Estimate) Fault {
	if t.Status != "estimated" {
		return Conflict
	}
	if actor != t.Owner {
		return Forbidden
	}
	if amount != e.Due() {
		return "mismatch"
	}
	t.Agreed, t.Status = e, "accepted"
	return ""
}
