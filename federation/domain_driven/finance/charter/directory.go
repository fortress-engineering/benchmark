// Package charter owns appointments, delegated authority and evidence of use.
package charter

type company struct {
	Owner, Currency, Status string
}

type unit struct {
	Company, Supervisor string
	Ceiling             int
	Status              string
}

type directory struct {
	Companies map[string]*company
	Units     map[string]*unit
}

func (d directory) incorporate(id, owner, currency string) string {
	if d.Companies[id] != nil {
		return "duplicate"
	}
	d.Companies[id] = &company{Owner: owner, Currency: currency, Status: "active"}
	return "ok"
}

func (d directory) branch(id, parent, supervisor string, ceiling int) string {
	if d.Units[id] != nil {
		return "duplicate"
	}
	firm := d.Companies[parent]
	if firm == nil {
		return "missing"
	}
	if firm.Status != "active" {
		return "conflict"
	}
	if firm.Owner == supervisor {
		return "separation"
	}
	if !positive(ceiling) {
		return "invalid"
	}
	d.Units[id] = &unit{Company: parent, Supervisor: supervisor, Ceiling: ceiling, Status: "active"}
	return "ok"
}

func (f *company) transition(from, to string) string {
	if f == nil {
		return "missing"
	}
	if f.Status != from {
		return "conflict"
	}
	f.Status = to
	return "ok"
}

func (u *unit) transition(from, to string) string {
	if u == nil {
		return "missing"
	}
	if u.Status != from {
		return "conflict"
	}
	u.Status = to
	return "ok"
}

// activeOffice is the authority in effect today, including after an appointment.
type activeOffice struct {
	*unit
	owner string
}

func (d directory) office(id string) (activeOffice, string) {
	u := d.Units[id]
	if u == nil {
		return activeOffice{}, "missing"
	}
	f := d.Companies[u.Company]
	if u.Status != "active" || f.Status != "active" {
		return activeOffice{}, "conflict"
	}
	return activeOffice{u, f.Owner}, "ok"
}

func (o activeOffice) principal(actor string) bool {
	return actor == o.owner || actor == o.Supervisor
}

func (d directory) appoint(id, replacement string) string {
	o, code := d.office(id)
	if code != "ok" {
		return code
	}
	if o.principal(replacement) {
		return "separation"
	}
	o.Supervisor = replacement
	return "ok"
}

func (u *unit) cap(amount int) string {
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
