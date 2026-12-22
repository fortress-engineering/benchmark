// Package treasury manages prefunded pockets and cross-company payments.
package treasury

type Position struct{ Cash, Reserved, Incoming, Blocked int }

func (p Position) Available() int { return p.Cash - p.Reserved - p.Blocked }

type Pocket struct {
	Unit, Company, Channel, Status string
	Position
}

type Deposit struct {
	Pocket string
	Amount int
}

type Facility struct {
	Source, Target  string
	Limit, Rate     int
	Status          string
	Exposure, Tolls int
}

type Book struct {
	Today      int
	Pockets    map[string]*Pocket
	Deposits   map[string]Deposit
	Facilities map[string]*Facility
	Payments   map[string]*Payment
}

func New() *Book {
	return &Book{Today: 1, Pockets: make(map[string]*Pocket), Deposits: make(map[string]Deposit), Facilities: make(map[string]*Facility), Payments: make(map[string]*Payment)}
}

func positive(n int) bool { return n > 0 && n <= 1000000 }

func (b *Book) Advance(day int) string {
	if day <= b.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	b.Today = day
	return "ok"
}

func (b *Book) Open(id, unit, channel string, d Directory) string {
	if b.Pockets[id] != nil {
		return "duplicate"
	}
	company, active, code := d.Unit(unit)
	if code != "ok" {
		return code
	}
	if !active {
		return "conflict"
	}
	b.Pockets[id] = &Pocket{Unit: unit, Company: company, Channel: channel, Status: "open"}
	return "ok"
}

func (b *Book) Deposit(id, pocket string, amount int) string {
	if _, exists := b.Deposits[id]; exists {
		return "duplicate"
	}
	p := b.Pockets[pocket]
	if p == nil {
		return "missing"
	}
	if p.Status != "open" {
		return "conflict"
	}
	if !positive(amount) {
		return "invalid"
	}
	p.Cash += amount
	b.Deposits[id] = Deposit{pocket, amount}
	return "ok"
}

func (b *Book) Suspend(id string, suspended bool) string {
	p := b.Pockets[id]
	if p == nil {
		return "missing"
	}
	if (p.Status == "suspended") == suspended {
		return "conflict"
	}
	if suspended {
		p.Status = "suspended"
	} else {
		p.Status = "open"
	}
	return "ok"
}

func validTerms(limit, rate int) bool { return positive(limit) && rate >= 0 && rate <= 10000 }

func (b *Book) Corridor(id, source, target string, limit, rate int) string {
	if b.Facilities[id] != nil {
		return "duplicate"
	}
	from, to := b.Pockets[source], b.Pockets[target]
	if from == nil || to == nil {
		return "missing"
	}
	if from.Company == to.Company {
		return "domestic"
	}
	if from.Channel != to.Channel {
		return "mismatch"
	}
	for _, f := range b.Facilities {
		if f.Source == source && f.Target == target {
			return "duplicate"
		}
	}
	if !validTerms(limit, rate) {
		return "invalid"
	}
	b.Facilities[id] = &Facility{Source: source, Target: target, Limit: limit, Rate: rate, Status: "active"}
	return "ok"
}

func (b *Book) Amend(id string, limit, rate int) string {
	f := b.Facilities[id]
	if f == nil {
		return "missing"
	}
	if !validTerms(limit, rate) {
		return "invalid"
	}
	if limit < f.Exposure {
		return "exposure"
	}
	f.Limit, f.Rate = limit, rate
	return "ok"
}

func (b *Book) Stop(id string, stopped bool) string {
	f := b.Facilities[id]
	if f == nil {
		return "missing"
	}
	if (f.Status == "stopped") == stopped {
		return "conflict"
	}
	if stopped {
		f.Status = "stopped"
	} else {
		f.Status = "active"
	}
	return "ok"
}

func (b *Book) Balance() map[string]Position {
	totals := make(map[string]Position)
	for _, p := range b.Pockets {
		t := totals[p.Company]
		t.Cash += p.Cash
		t.Blocked += p.Blocked
		t.Incoming += p.Incoming
		t.Reserved += p.Reserved
		totals[p.Company] = t
	}
	return totals
}
