// Package charter owns corporate structure and delegated authority.
package charter

type Company struct{ Owner, Currency, Status string }
type Unit struct {
	Company, Supervisor string
	Ceiling             int
	Status              string
}

type Registry struct {
	Today, Generation int
	Companies         map[string]*Company
	Units             map[string]*Unit
	Mandates          map[string]*Mandate
	Receipts          Journal
}

func New(receipts Journal) *Registry {
	return &Registry{
		Today: 1, Generation: 1, Companies: make(map[string]*Company),
		Units: make(map[string]*Unit), Mandates: make(map[string]*Mandate), Receipts: receipts,
	}
}

func positive(n int) bool { return n > 0 && n <= 1000000 }

func (r *Registry) Advance(day int) string {
	if day <= r.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	r.Today = day
	return "ok"
}

func (r *Registry) Incorporate(id, owner, currency string) string {
	if r.Companies[id] != nil {
		return "duplicate"
	}
	r.Companies[id] = &Company{owner, currency, "active"}
	return "ok"
}

func (r *Registry) Establish(id, company, supervisor string, ceiling int) string {
	if r.Units[id] != nil {
		return "duplicate"
	}
	c := r.Companies[company]
	if c == nil {
		return "missing"
	}
	if c.Status != "active" {
		return "conflict"
	}
	if c.Owner == supervisor {
		return "separation"
	}
	if !positive(ceiling) {
		return "invalid"
	}
	r.Units[id] = &Unit{company, supervisor, ceiling, "active"}
	return "ok"
}

func (r *Registry) SetFrozen(id string, frozen bool) string {
	c := r.Companies[id]
	if c == nil {
		return "missing"
	}
	if (c.Status == "frozen") == frozen {
		return "conflict"
	}
	if frozen {
		c.Status = "frozen"
	} else {
		c.Status = "active"
	}
	return "ok"
}

func (r *Registry) SetHalted(id string, halted bool) string {
	u := r.Units[id]
	if u == nil {
		return "missing"
	}
	if (u.Status == "halted") == halted {
		return "conflict"
	}
	if halted {
		u.Status = "halted"
	} else {
		u.Status = "active"
	}
	return "ok"
}

func (r *Registry) operating(id string) (*Unit, string) {
	u := r.Units[id]
	if u == nil {
		return nil, "missing"
	}
	if u.Status != "active" || r.Companies[u.Company].Status != "active" {
		return nil, "conflict"
	}
	return u, "ok"
}

func (r *Registry) Appoint(id, supervisor string) string {
	u, code := r.operating(id)
	if code != "ok" {
		return code
	}
	if supervisor == u.Supervisor || supervisor == r.Companies[u.Company].Owner {
		return "separation"
	}
	u.Supervisor = supervisor
	return "ok"
}

func (r *Registry) Cap(id string, amount int) string {
	u := r.Units[id]
	if u == nil {
		return "missing"
	}
	if u.Status != "active" {
		return "conflict"
	}
	if !positive(amount) {
		return "invalid"
	}
	u.Ceiling = amount
	return "ok"
}
