package domain

type Company struct {
	Owner, Currency, Status string
}

type Unit struct {
	Company, Supervisor, Status string
	Ceiling                     int
}

func (u *Unit) Appoint(owner, actor string) Failure {
	if actor == owner || actor == u.Supervisor {
		return Separation
	}
	u.Supervisor = actor
	return ""
}

func (u *Unit) Cap(amount int) Failure {
	if !Positive(amount) {
		return Invalid
	}
	u.Ceiling = amount
	return ""
}

type Right struct {
	Unit, Holder, Role, Status string
	Budget, Expiry, Spent      int
}

type Terms struct {
	Parent          string
	MaxCount, Count int
}

type Mandate struct {
	Right
	Terms
}

func (m Mandate) Remaining() int { return m.Budget - m.Spent }

func (m Mandate) CheckGrant(today int, owner, supervisor, signer string) Failure {
	if signer != supervisor {
		return "denied"
	}
	if m.Holder == owner || m.Holder == signer {
		return Separation
	}
	switch m.Role {
	case "release", "receive", "inspect", "procure", "report", "employ", "ship", "refund", "audit":
	default:
		return Invalid
	}
	if !Positive(m.Budget) || !ValidThrough(today, m.Expiry) {
		return Invalid
	}
	return ""
}

func (m Mandate) CheckSponsor(today int) Failure {
	if m.Status != "active" || m.Parent != "" {
		return Conflict
	}
	if m.Expiry < today {
		return "expired"
	}
	return ""
}

func (m Mandate) CheckChild(root Mandate, today int, owner, supervisor, signer string) Failure {
	if signer != root.Holder {
		return "denied"
	}
	if m.Holder == signer || m.Holder == owner || m.Holder == supervisor {
		return Separation
	}
	if !Positive(m.Budget) || m.Expiry < today || m.Expiry > root.Expiry || m.MaxCount < 1 || m.MaxCount > 1000 {
		return Invalid
	}
	return ""
}

func (m *Mandate) Revoke(actor, owner, supervisor string) Failure {
	if m.Status != "active" {
		return Conflict
	}
	if actor != owner && actor != supervisor {
		return "denied"
	}
	m.Status = "revoked"
	return ""
}

type Signature struct {
	Mandate, Unit, Holder, Role string
	Amount                      int
}

type Receipt struct {
	Signature
	SignedDay int
}

// Authorize checks the whole chain before either budget can be debited.
func (m Mandate) Authorize(s Signature, today int, parent *Mandate, u Unit, firm Company) Failure {
	if m.Unit != s.Unit || m.Holder != s.Holder || m.Role != s.Role {
		return "denied"
	}
	if m.Status != "active" || parent != nil && parent.Status != "active" {
		return Conflict
	}
	if m.Expiry < today {
		return "expired"
	}
	if u.Status != "active" || firm.Status != "active" {
		return Conflict
	}
	if s.Holder == u.Supervisor || s.Holder == firm.Owner {
		return Separation
	}
	if !Positive(s.Amount) {
		return Invalid
	}
	if s.Amount > u.Ceiling {
		return "ceiling"
	}
	if m.MaxCount > 0 && m.Count >= m.MaxCount {
		return "quota"
	}
	if s.Amount > m.Remaining() || parent != nil && s.Amount > parent.Remaining() {
		return "budget"
	}
	return ""
}

func (m *Mandate) Charge(amount int) {
	m.Spent += amount
	m.Count++
}
