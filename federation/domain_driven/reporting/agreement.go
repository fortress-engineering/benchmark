package reporting

import "sort"

type revenueBook struct {
	Unit, Company, Controller, Status string
}

func (b *revenueBook) changeAccess(from, to string) string {
	if b.Status != from {
		return "conflict"
	}
	b.Status = to
	return ""
}

type agreedPrice struct {
	Current  int64
	Revision int
}

// Before migration an agreement has a single Price. Afterwards the source
// evidence and the revisable amount are independent physical fields.
type agreement struct {
	Book, Kind, Key, Maker, Status string
	Price                          int64        `json:",omitempty"`
	Original                       int64        `json:",omitempty"`
	Consideration                  *agreedPrice `json:",omitempty"`
	Lines                          map[string]*commitment
}

type commitment struct {
	Price        int64
	Start, End   int
	Kind, Status string
	Allocation   int64
	Delivery     int
	Sealed       int64
}

func (a *agreement) upgrade() {
	a.Original = a.Price
	a.Consideration = &agreedPrice{Current: a.Price, Revision: 1}
	a.Price = 0
}

func (a *agreement) original() int64 {
	if a.Consideration == nil {
		return a.Price
	}
	return a.Original
}

func (a *agreement) current() int64 {
	if a.Consideration == nil {
		return a.Price
	}
	return a.Consideration.Current
}

func (a *agreement) sealedRevenue() int64 {
	var total int64
	for _, line := range a.Lines {
		total += line.Sealed
	}
	return total
}

func (a *agreement) split(id string, price int64, start, duration int, kind string, closed int) string {
	if a.Status != "draft" {
		return "conflict"
	}
	if price < 1 || price > 1000000 || start <= closed || start > 365000 || duration < 1 || duration > 365 || start+duration-1 > 365000 || (kind != "straight" && kind != "point") {
		return "invalid"
	}
	count := 0
	for _, line := range a.Lines {
		if line.Status != "removed" {
			count++
		}
	}
	if count >= 32 {
		return "limit"
	}
	a.Lines[id] = &commitment{Price: price, Start: start, End: start + duration - 1, Kind: kind, Status: "planned"}
	return ""
}

func (a *agreement) remove(id string) string {
	line := a.Lines[id]
	if a.Status != "draft" || line.Status != "planned" {
		return "conflict"
	}
	line.Status = "removed"
	return ""
}

func (a *agreement) cancel(actor string) string {
	if a.Status != "draft" {
		return "conflict"
	}
	if actor != a.Maker {
		return "denied"
	}
	a.Status = "void"
	for _, line := range a.Lines {
		if line.Status == "planned" {
			line.Status = "void"
		}
	}
	return ""
}

// Hamilton allocation is computed in full before changing any commitment.
// Both submission and credits must conserve cents without starving a line.
func (a *agreement) allocate(amount int64) string {
	type portion struct {
		id               string
		floor, remainder int64
	}
	var total int64
	var parts []portion
	for id, line := range a.Lines {
		switch line.Status {
		case "planned", "live", "delivered":
			total += line.Price
			parts = append(parts, portion{id: id})
		}
	}
	if len(parts) == 0 {
		return "empty"
	}
	residual := amount
	for i := range parts {
		p := &parts[i]
		weighted := amount * a.Lines[p.id].Price
		p.floor, p.remainder = weighted/total, weighted%total
		residual -= p.floor
	}
	sort.Slice(parts, func(i, j int) bool {
		x, y := parts[i], parts[j]
		if x.remainder == y.remainder {
			return x.id < y.id
		}
		return x.remainder > y.remainder
	})
	for i := range parts {
		if int64(i) < residual {
			parts[i].floor++
		}
		if parts[i].floor == 0 {
			return "small"
		}
	}
	for _, p := range parts {
		a.Lines[p.id].Allocation = p.floor
	}
	return ""
}

func (a *agreement) submit() string {
	if a.Status != "draft" {
		return "conflict"
	}
	if err := a.allocate(a.original()); err != "" {
		return err
	}
	a.Status = "submitted"
	for _, line := range a.Lines {
		if line.Status == "planned" {
			line.Status = "awaiting"
		}
	}
	return ""
}

func (a *agreement) authorize(open bool, actor, controller string, closed int, sign func() string) string {
	if a.Status != "submitted" {
		return "conflict"
	}
	if open {
		return "pending"
	}
	if actor != controller {
		return "denied"
	}
	for _, line := range a.Lines {
		if line.Status == "awaiting" && line.Start <= closed {
			return "closed"
		}
	}
	if err := sign(); err != "" {
		return err
	}
	a.Status = "active"
	for _, line := range a.Lines {
		if line.Status == "awaiting" {
			line.Status = "live"
		}
	}
	return ""
}

func (a *agreement) returnToDraft(unsigned func() string) string {
	if a.Status != "submitted" {
		return "conflict"
	}
	if err := unsigned(); err != "" {
		return err
	}
	a.Status = "draft"
	for _, line := range a.Lines {
		if line.Status == "awaiting" {
			line.Status = "planned"
			line.Allocation = 0
		}
	}
	return ""
}

func (l *commitment) deliver(day, today, closed int, open bool) string {
	if l.Status != "live" {
		return "conflict"
	}
	if open {
		return "pending"
	}
	if l.Kind != "point" {
		return "mismatch"
	}
	if day < l.Start || day > l.End || day > today || day <= closed {
		return "invalid"
	}
	l.Status = "delivered"
	l.Delivery = day
	return ""
}

func (l *commitment) cumulative(day int) int64 {
	if l.Kind == "point" {
		if l.Delivery != 0 && l.Delivery <= day {
			return l.Allocation
		}
		return 0
	}
	duration := l.End - l.Start + 1
	elapsed := min(duration, max(0, day-l.Start+1))
	return l.Allocation * int64(elapsed) / int64(duration)
}

type creditProposal struct {
	Agreement, Actor, Status string
	Amount                   int64
	Revision                 int
}

func (a *agreement) propose(id, actor, controller string, amount int64) (*creditProposal, string) {
	if a.Status != "active" {
		return nil, "conflict"
	}
	if actor == controller {
		return nil, "separation"
	}
	if amount < 1 || amount >= a.current() {
		return nil, "invalid"
	}
	return &creditProposal{Agreement: id, Actor: actor, Status: "proposed", Amount: amount, Revision: a.Consideration.Revision}, ""
}

func (p *creditProposal) reject(actor, controller string) string {
	if p.Status != "proposed" {
		return "conflict"
	}
	if actor != controller {
		return "denied"
	}
	p.Status = "rejected"
	return ""
}

func (a *agreement) apply(p *creditProposal, open bool, actor, controller string) string {
	if p.Status != "proposed" {
		return "conflict"
	}
	if open {
		return "pending"
	}
	if actor != controller {
		return "denied"
	}
	if p.Revision != a.Consideration.Revision {
		return "stale"
	}
	if err := a.allocate(p.Amount); err != "" {
		return err
	}
	a.Consideration.Current = p.Amount
	a.Consideration.Revision++
	p.Status = "applied"
	return ""
}
