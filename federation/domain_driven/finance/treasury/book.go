// Package treasury owns the group cash book. A reservation, including
// both pocket entries and corridor exposure, has one consistency boundary.
package treasury

type book struct {
	Today     int
	Pockets   map[string]*pocket
	Deposits  map[string]deposit
	Corridors map[string]*corridor
	Transfers map[string]*transfer
}

type position struct {
	Cash, Reserved, Incoming, Blocked int
}

func (p position) available() int { return p.Cash - p.Reserved - p.Blocked }

type pocket struct {
	Unit, Company, Channel, Status string
	position
}

type deposit struct {
	Pocket string
	Amount int
}

type corridor struct {
	Source, Target  string
	Limit, Rate     int
	Status          string
	Exposure, Tolls int
}

func positive(amount int) bool { return amount > 0 && amount <= 1_000_000 }

func (b *book) advance(day int) string {
	if day <= b.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	b.Today = day
	return "ok"
}

type unitDirectory interface {
	activeCompany(unit string) (company, code string)
}

func (b *book) open(id, unit, channel string, directory unitDirectory) string {
	if b.Pockets[id] != nil {
		return "duplicate"
	}
	company, code := directory.activeCompany(unit)
	if code != "ok" {
		return code
	}
	b.Pockets[id] = &pocket{Unit: unit, Company: company, Channel: channel, Status: "open"}
	return "ok"
}

func (b *book) deposit(id, into string, amount int) string {
	if _, found := b.Deposits[id]; found {
		return "duplicate"
	}
	p := b.Pockets[into]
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
	b.Deposits[id] = deposit{into, amount}
	return "ok"
}

func (p *pocket) transition(from, to string) string {
	if p == nil {
		return "missing"
	}
	if p.Status != from {
		return "conflict"
	}
	p.Status = to
	return "ok"
}

func (b *book) establish(id, from, to string, limit, rate int) string {
	if b.Corridors[id] != nil {
		return "duplicate"
	}
	source, target := b.Pockets[from], b.Pockets[to]
	if source == nil || target == nil {
		return "missing"
	}
	if source.Company == target.Company {
		return "domestic"
	}
	if source.Channel != target.Channel {
		return "mismatch"
	}
	for _, other := range b.Corridors {
		if other.Source == from && other.Target == to {
			return "duplicate"
		}
	}
	route := &corridor{Source: from, Target: to, Status: "active"}
	if code := route.amend(limit, rate); code != "ok" {
		return code
	}
	b.Corridors[id] = route
	return "ok"
}

func (r *corridor) amend(limit, rate int) string {
	if r == nil {
		return "missing"
	}
	if !positive(limit) || rate < 0 || rate > 10000 {
		return "invalid"
	}
	if limit < r.Exposure {
		return "exposure"
	}
	r.Limit, r.Rate = limit, rate
	return "ok"
}

func (r *corridor) transition(from, to string) string {
	if r == nil {
		return "missing"
	}
	if r.Status != from {
		return "conflict"
	}
	r.Status = to
	return "ok"
}

func (r *corridor) quote(principal int) int {
	return (principal*r.Rate + 5000) / 10000
}
