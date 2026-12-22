// Package warranty owns the replacement allowance across all authorizations
// of a shipment. A retail return can block performance but cannot free units.
package warranty

type Authorization struct {
	Order, Clerk, Agent, Status string
	Units, Until                int
}

type Register struct {
	issued map[string]Authorization
}

func Open() *Register {
	return &Register{issued: make(map[string]Authorization)}
}

// Issue receives a confirmed shipment and its original quantity.
func (r *Register) Issue(order string, quantity int, key, clerk string, today, until, units int) string {
	if key == "" || clerk == "" {
		return "invalid"
	}
	if _, taken := r.issued[key]; taken {
		return "duplicate"
	}
	if until <= today || until > 365000 {
		return "invalid"
	}
	remaining := quantity
	for _, a := range r.issued {
		if a.Order == order && a.Status != "void" {
			remaining -= a.Units
		}
	}
	if units < 1 || units > remaining {
		return "capacity"
	}
	r.issued[key] = Authorization{Order: order, Clerk: clerk, Status: "open", Units: units, Until: until}
	return "ok"
}

func (r *Register) Validate(key, agent string, today int, shipped func(string) bool) string {
	a, exists := r.issued[key]
	if !exists {
		return "missing"
	}
	if a.Status != "open" || !shipped(a.Order) {
		return "conflict"
	}
	if today > a.Until {
		return "expired"
	}
	if agent == "" || agent == a.Clerk {
		return "forbidden"
	}
	a.Status, a.Agent = "approved", agent
	r.issued[key] = a
	return "ok"
}

func (r *Register) Replace(key string, units int, shipped func(string) bool) string {
	a, exists := r.issued[key]
	if !exists {
		return "missing"
	}
	if a.Status != "approved" || !shipped(a.Order) {
		return "conflict"
	}
	if units != a.Units {
		return "mismatch"
	}
	a.Status = "replaced"
	r.issued[key] = a
	return "ok"
}

func (r *Register) Withdraw(key string) string {
	a, exists := r.issued[key]
	if !exists {
		return "missing"
	}
	if a.Status != "open" && a.Status != "approved" {
		return "conflict"
	}
	a.Status = "void"
	r.issued[key] = a
	return "ok"
}

func (r *Register) Each(visit func(string, Authorization)) {
	for key, auth := range r.issued {
		visit(key, auth)
	}
}
