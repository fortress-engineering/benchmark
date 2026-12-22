package charter

// The register commits both legs of a delegated charge and its receipt
// together. A submandate confers rights, never a reservation of budget.
type register struct {
	directory
	Generation, Today int
	Mandates          map[string]*mandate
	Receipts          map[string]map[string]receipt // consumer then request, including slashes
}

type mandate struct {
	Unit, Holder, Role string
	Budget, Expiry     int
	Status             string
	Spent              int
	Terms              *delegation `json:",omitempty"` // physically absent in generation one
}

type delegation struct {
	Parent          string
	MaxCount, Count int
}

func positive(amount int) bool { return amount > 0 && amount <= 1_000_000 }

func (r *register) advance(day int) string {
	if day <= r.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	r.Today = day
	return "ok"
}

func validRole(role string) bool {
	switch role {
	case "release", "receive", "inspect", "procure", "report", "employ", "ship", "refund", "audit":
		return true
	}
	return false
}

func (r *register) grant(id, office, holder, supervisor, role string, budget, expiry int) string {
	if r.Mandates[id] != nil {
		return "duplicate"
	}
	o, code := r.office(office)
	if code != "ok" {
		return code
	}
	if supervisor != o.Supervisor {
		return "denied"
	}
	if o.principal(holder) {
		return "separation"
	}
	if !validRole(role) || !positive(budget) || expiry < r.Today || expiry > 365000 {
		return "invalid"
	}
	m := &mandate{Unit: office, Holder: holder, Role: role, Budget: budget, Expiry: expiry, Status: "active"}
	if r.Generation == 2 {
		m.Terms = &delegation{}
	}
	r.Mandates[id] = m
	return "ok"
}

func (r *register) sponsor(id, parent, holder, sponsor string, budget, expiry, count int) string {
	if r.Generation != 2 {
		return "upgrade"
	}
	if r.Mandates[id] != nil {
		return "duplicate"
	}
	root := r.Mandates[parent]
	if root == nil {
		return "missing"
	}
	if root.Status != "active" || root.Terms.Parent != "" {
		return "conflict"
	}
	if root.Expiry < r.Today {
		return "expired"
	}
	o, code := r.office(root.Unit)
	if code != "ok" {
		return code
	}
	if root.Holder != sponsor {
		return "denied"
	}
	if sponsor == holder || o.principal(holder) {
		return "separation"
	}
	if !positive(budget) || expiry < r.Today || expiry > root.Expiry || count < 1 || count > 1000 {
		return "invalid"
	}
	r.Mandates[id] = &mandate{Unit: root.Unit, Holder: holder, Role: root.Role,
		Budget: budget, Expiry: expiry, Status: "active", Terms: &delegation{Parent: parent, MaxCount: count}}
	return "ok"
}

func (r *register) revoke(id, actor string) string {
	m := r.Mandates[id]
	if m == nil {
		return "missing"
	}
	if m.Status != "active" {
		return "conflict"
	}
	// Revocation remains possible when the office cannot exercise authority.
	u := r.Units[m.Unit]
	if actor != u.Supervisor && actor != r.Companies[u.Company].Owner {
		return "denied"
	}
	m.Status = "revoked"
	return "ok"
}

func (r *register) upgrade() string {
	if r.Generation != 1 {
		return "conflict"
	}
	for _, m := range r.Mandates {
		m.Terms = &delegation{}
	}
	r.visitReceipts(func(_, _ string, rec receipt) {
		r.Mandates[rec.Mandate].Terms.Count++
	})
	r.Generation = 2
	return "ok"
}
