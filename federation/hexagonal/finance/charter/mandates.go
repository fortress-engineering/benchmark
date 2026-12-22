package charter

// Grant contains the lifetime terms common to both generations.
type Grant struct {
	Unit, Holder, Role string
	Budget, Expiry     int
	Status             string
	Spent              int
}

type Mandate struct {
	Grant
	Parent          string
	MaxCount, Count int
}

func (m *Mandate) Remaining() int { return m.Budget - m.Spent }

func (r *Registry) Grant(id, unit, holder, supervisor, role string, budget, expiry int) string {
	if r.Mandates[id] != nil {
		return "duplicate"
	}
	u, code := r.operating(unit)
	if code != "ok" {
		return code
	}
	if supervisor != u.Supervisor {
		return "denied"
	}
	if holder == supervisor || holder == r.Companies[u.Company].Owner {
		return "separation"
	}
	switch role {
	case "release", "receive", "inspect", "procure", "report", "employ", "ship", "refund", "audit":
	default:
		return "invalid"
	}
	if !positive(budget) || expiry < r.Today || expiry > 365000 {
		return "invalid"
	}
	r.Mandates[id] = &Mandate{Grant: Grant{unit, holder, role, budget, expiry, "active", 0}}
	return "ok"
}

func (r *Registry) Sponsor(id, parent, holder, sponsor string, budget, expiry, limit int) string {
	if r.Generation == 1 {
		return "upgrade"
	}
	if r.Mandates[id] != nil {
		return "duplicate"
	}
	root := r.Mandates[parent]
	if root == nil {
		return "missing"
	}
	if root.Parent != "" || root.Status != "active" {
		return "conflict"
	}
	if r.Today > root.Expiry {
		return "expired"
	}
	u, code := r.operating(root.Unit)
	if code != "ok" {
		return code
	}
	if sponsor != root.Holder {
		return "denied"
	}
	if holder == sponsor || holder == u.Supervisor || holder == r.Companies[u.Company].Owner {
		return "separation"
	}
	if !positive(budget) || expiry < r.Today || expiry > root.Expiry || limit < 1 || limit > 1000 {
		return "invalid"
	}
	r.Mandates[id] = &Mandate{
		Grant:  Grant{root.Unit, holder, root.Role, budget, expiry, "active", 0},
		Parent: parent, MaxCount: limit,
	}
	return "ok"
}

func (r *Registry) Revoke(id, actor string) string {
	m := r.Mandates[id]
	if m == nil {
		return "missing"
	}
	if m.Status != "active" {
		return "conflict"
	}
	u := r.Units[m.Unit]
	if actor != u.Supervisor && actor != r.Companies[u.Company].Owner {
		return "denied"
	}
	m.Status = "revoked"
	return "ok"
}

func (r *Registry) Upgrade() string {
	if r.Generation != 1 {
		return "conflict"
	}
	// In generation one every receipt charges exactly one root.
	r.Receipts.Visit(func(_ Request, s Signature) { r.Mandates[s.Mandate].Count++ })
	r.Generation = 2
	return "ok"
}

func (r *Registry) Terms(id string) (*Mandate, string) {
	if r.Generation == 1 {
		return nil, "upgrade"
	}
	m := r.Mandates[id]
	if m == nil {
		return nil, "missing"
	}
	return m, "ok"
}
