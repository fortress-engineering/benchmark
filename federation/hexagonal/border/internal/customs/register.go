// Package customs owns the register and the use cases for one customs authority.
// One invocation works on a private register. Blank outcome means success.
package customs

type Register struct {
	Today        int
	Importers    map[string]*Importer
	Tariffs      map[string]Tariff
	Bans         map[string]bool
	Bonds        map[string]*Bond
	Declarations map[string]*Declaration
	Items        map[string]*Item
	Payments     map[string]Payment
	Deliveries   map[string]*Delivery
}

func New() *Register {
	return &Register{
		Today: 1, Importers: make(map[string]*Importer), Tariffs: make(map[string]Tariff),
		Bans: make(map[string]bool), Bonds: make(map[string]*Bond),
		Declarations: make(map[string]*Declaration), Items: make(map[string]*Item),
		Payments: make(map[string]Payment), Deliveries: make(map[string]*Delivery),
	}
}

type Directory interface {
	Unit(id string) (company, status, failure string)
}

type Importer struct {
	Unit, Company, Broker, Status string
}

type Tariff struct {
	SKU, Origin              string
	DutyRate, VATRate, Start int
}

type Assessment struct {
	Schedule  string
	Duty, VAT int
}

func positive(n int) bool { return n >= 1 && n <= 1000000 }

func (r *Register) Advance(day int) string {
	if day <= r.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	r.Today = day
	return ""
}

func (r *Register) Enroll(id, unit, broker string, directory Directory) string {
	if r.Importers[id] != nil {
		return "duplicate"
	}
	company, status, failure := directory.Unit(unit)
	if failure != "" {
		return failure
	}
	if status != "active" {
		return "conflict"
	}
	r.Importers[id] = &Importer{Unit: unit, Company: company, Broker: broker, Status: "licensed"}
	return ""
}

func (r *Register) licensed(id string) string {
	a := r.Importers[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "licensed" {
		return "conflict"
	}
	return ""
}

func (r *Register) Suspend(id string) string {
	if failure := r.licensed(id); failure != "" {
		return failure
	}
	r.Importers[id].Status = "suspended"
	return ""
}

func (r *Register) License(id string) string {
	a := r.Importers[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "suspended" {
		return "conflict"
	}
	a.Status = "licensed"
	return ""
}

func (r *Register) Schedule(id string, t Tariff) string {
	if _, exists := r.Tariffs[id]; exists {
		return "duplicate"
	}
	if t.DutyRate < 0 || t.DutyRate > 10000 || t.VATRate < 0 || t.VATRate > 10000 ||
		t.Start < r.Today || t.Start > 365000 {
		return "invalid"
	}
	for _, prior := range r.Tariffs {
		if prior.SKU == t.SKU && prior.Origin == t.Origin && prior.Start == t.Start {
			return "duplicate"
		}
	}
	r.Tariffs[id] = t
	return ""
}

func (r *Register) Prohibit(origin string, ban bool) string {
	if r.Bans[origin] == ban {
		return "conflict"
	}
	if ban {
		r.Bans[origin] = true
	} else {
		delete(r.Bans, origin)
	}
	return ""
}

func levy(value, rate int) int { return (value*rate + 5000) / 10000 }

func (r *Register) Quote(sku, origin string, value int) (Assessment, string) {
	if r.Bans[origin] {
		return Assessment{}, "embargo"
	}
	if !positive(value) {
		return Assessment{}, "invalid"
	}
	var current Tariff
	var schedule string
	for id, t := range r.Tariffs {
		if t.SKU == sku && t.Origin == origin && t.Start <= r.Today && t.Start > current.Start {
			schedule, current = id, t
		}
	}
	if schedule == "" {
		return Assessment{}, "missing"
	}
	duty := levy(value, current.DutyRate)
	return Assessment{Schedule: schedule, Duty: duty, VAT: levy(value+duty, current.VATRate)}, ""
}
