package domain

type Group struct {
	Officer, Currency string
	LastDay, Releases int
}

type Affiliation struct {
	Book, Unit, Company string
	Share               int
}

type Member struct {
	Affiliation
	Group, Status string
}

func (m *Member) Exclude() Failure {
	if m.Status != "active" {
		return Conflict
	}
	m.Status = "excluded"
	return ""
}

func (m *Member) Reinstate() Failure {
	if m.Status != "excluded" {
		return Conflict
	}
	m.Status = "active"
	return ""
}

func (m *Member) Stake(share int) Failure {
	if share < 1 || share > 10000 {
		return Invalid
	}
	m.Share = share
	return ""
}

type Participation struct {
	Affiliation
	Rate int
}

type RollItem struct {
	Book, Agreement, Line string
	Delta                 int
}

type Import struct {
	RollItem
	Member                               string
	Converted, Owned                     int
	Status, Source, Counterparty, Signer string
}

type Total struct{ Exposure, Attributable, Eliminated int }

func (t Total) Reported() int { return t.Attributable - t.Eliminated }

type Pack struct {
	Group, Cut, Preparer, Status string
	ReleasedDay, Number          int
	Perimeter                    map[string]*Participation
	Imports                      map[string]*Import
	Totals                       map[string]Total
}

func (p *Pack) Rate(member string, rate int) Failure {
	if p.Status != "collecting" {
		return Conflict
	}
	m := p.Perimeter[member]
	if m == nil {
		return Missing
	}
	if rate < 1 || rate > 50000 {
		return Invalid
	}
	m.Rate = rate
	return ""
}

func (p Pack) CanGather() Failure {
	if p.Status != "collecting" {
		return Conflict
	}
	for _, m := range p.Perimeter {
		if m.Rate == 0 {
			return "rate"
		}
	}
	return ""
}

// Scale rounds magnitude half up. Conversion and ownership round separately.
func scale(amount, rate int) int {
	if amount < 0 {
		return -((-amount*rate + 5000) / 10000)
	}
	return (amount*rate + 5000) / 10000
}

func (p *Pack) Gather(roll map[string]RollItem) Failure {
	members := make(map[string]string, len(p.Perimeter))
	for id, m := range p.Perimeter {
		members[m.Book] = id
	}
	entries := make(map[string]*Import)
	for id, item := range roll {
		member, covered := members[item.Book]
		if !covered {
			continue
		}
		if item.Delta < -1000000 || item.Delta > 1000000 {
			return Invalid
		}
		m := p.Perimeter[member]
		converted := scale(item.Delta, m.Rate)
		entries[id] = &Import{RollItem: item, Member: member, Converted: converted, Owned: scale(converted, m.Share), Status: "pending"}
	}
	p.Imports = entries
	p.Status = "gathered"
	return ""
}

func (p Pack) Entry(id string) (*Import, Failure) {
	if p.Status != "gathered" {
		return nil, Conflict
	}
	e := p.Imports[id]
	if e == nil {
		return nil, Missing
	}
	return e, ""
}

func (e *Import) Classify(source Source) {
	e.Source = source.Key
	e.Status = "external"
	if source.Kind == "transfer" {
		e.Status = "internal"
	}
}

func (p Pack) Match(entry, member, actor, officer string, amount int) Failure {
	e, err := p.Entry(entry)
	if err != "" {
		return err
	}
	if e.Status != "internal" {
		return Conflict
	}
	m := p.Perimeter[member]
	if m == nil {
		return Missing
	}
	if m.Company == p.Perimeter[e.Member].Company {
		return "domestic"
	}
	if actor == p.Preparer || actor == officer {
		return "separation"
	}
	if amount != e.Converted {
		return "mismatch"
	}
	e.Status, e.Counterparty, e.Signer = "matched", member, actor
	return ""
}

func (p Pack) Contest(entry string) Failure {
	e, err := p.Entry(entry)
	if err != "" {
		return err
	}
	if e.Status != "matched" {
		return Conflict
	}
	e.Status = "disputed"
	return ""
}

func (p Pack) Resolve(entry, actor, officer string) Failure {
	e, err := p.Entry(entry)
	if err != "" {
		return err
	}
	if e.Status != "disputed" {
		return Conflict
	}
	if actor != officer {
		return "denied"
	}
	e.Status = "matched"
	return ""
}

func (p *Pack) Submit() Failure {
	if p.Status != "gathered" {
		return Conflict
	}
	totals := make(map[string]Total)
	for _, m := range p.Perimeter {
		totals[m.Company] = Total{}
	}
	for _, e := range p.Imports {
		if e.Status != "matched" && e.Status != "external" {
			return "incomplete"
		}
		company := p.Perimeter[e.Member].Company
		t := totals[company]
		t.Exposure += e.Converted
		t.Attributable += e.Owned
		if e.Status == "matched" {
			t.Eliminated += e.Owned
		}
		totals[company] = t
	}
	p.Totals = totals
	p.Status = "submitted"
	return ""
}

func (p *Pack) Void() Failure {
	if p.Status != "collecting" && p.Status != "gathered" {
		return Conflict
	}
	p.Status = "void"
	return ""
}

func (p Pack) SigningUnit() string {
	first := ""
	for id := range p.Perimeter {
		if first == "" || id < first {
			first = id
		}
	}
	return p.Perimeter[first].Unit
}

func (p *Pack) Release(g *Group, day int) Failure {
	if p.Status != "signed" {
		return Conflict
	}
	if day < 1 || day > 365000 {
		return Invalid
	}
	if day <= g.LastDay {
		return "stale"
	}
	g.LastDay = day
	g.Releases++
	p.ReleasedDay, p.Number, p.Status = day, g.Releases, "released"
	return ""
}

func (p Pack) Variance(earlier Pack) (map[string]int, Failure) {
	if earlier.Status != "released" {
		return nil, Conflict
	}
	if earlier.Group != p.Group {
		return nil, "mismatch"
	}
	if earlier.Number >= p.Number {
		return nil, "stale"
	}
	changes := make(map[string]int)
	for company, t := range earlier.Totals {
		changes[company] = -t.Reported()
	}
	for company, t := range p.Totals {
		changes[company] += t.Reported()
	}
	return changes, ""
}
