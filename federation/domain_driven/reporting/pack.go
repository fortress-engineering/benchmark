package reporting

type bookIdentity struct {
	Book, Unit, Company string
}

type member struct {
	Group    string
	Identity bookIdentity
	Share    int64
	Status   string
}

func (m *member) changeStatus(from, to string) string {
	if m.Status != from {
		return "conflict"
	}
	m.Status = to
	return ""
}

func (m *member) stake(share int64) string {
	if share < 1 || share > 10000 {
		return "invalid"
	}
	m.Share = share
	return ""
}

type group struct {
	Officer, Currency string
	Releases          []string
	LastDay           int
}

type participation struct {
	Identity    bookIdentity
	Share, Rate int64
}

type pack struct {
	Group, Cut, Preparer, Status string
	Perimeter                    map[string]*participation
	Imports                      map[string]*importedEntry
	Totals                       map[string]companyTotals
	ReleasedDay, Number          int
}

// Value copies sever the pack's relationship with changing membership.
func freezePerimeter(groupID, cut, preparer string, members map[string]*member) (*pack, string) {
	perimeter := map[string]*participation{}
	for id, m := range members {
		if m.Group == groupID && m.Status == "active" {
			perimeter[id] = &participation{Identity: m.Identity, Share: m.Share}
		}
	}
	if len(perimeter) == 0 {
		return nil, "empty"
	}
	return &pack{Group: groupID, Cut: cut, Preparer: preparer, Status: "collecting", Perimeter: perimeter, Imports: map[string]*importedEntry{}}, ""
}

func (p *pack) rate(member string, amount int64) string {
	if p.Status != "collecting" {
		return "conflict"
	}
	stake := p.Perimeter[member]
	if stake == nil {
		return "missing"
	}
	if amount < 1 || amount > 50000 {
		return "invalid"
	}
	stake.Rate = amount
	return ""
}

type reportedMovement struct {
	Book, Agreement, Line string
	Delta                 int64
}

type importedEntry struct {
	Member, Agreement, Line string
	Delta, Converted, Owned int64
	Pair                    classification
}

// Convert and attribute as two settlements. In particular, rounding a
// negative half unit must increase its magnitude in either settlement.
func scale(amount, rate int64) int64 {
	if amount < 0 {
		return -((-amount*rate + 5000) / 10000)
	}
	return (amount*rate + 5000) / 10000
}

func (p *pack) gather(fetch func(string) (map[string]reportedMovement, string)) string {
	if p.Status != "collecting" {
		return "conflict"
	}
	byBook := map[string]string{}
	for id, stake := range p.Perimeter {
		if stake.Rate == 0 {
			return "rate"
		}
		byBook[stake.Identity.Book] = id
	}
	movements, err := fetch(p.Cut)
	if err != "" {
		return err
	}
	imports := map[string]*importedEntry{}
	for id, m := range movements {
		member, covered := byBook[m.Book]
		if !covered {
			continue
		}
		if m.Delta < -1000000 || m.Delta > 1000000 {
			return "invalid"
		}
		stake := p.Perimeter[member]
		converted := scale(m.Delta, stake.Rate)
		imports[id] = &importedEntry{
			Member: member, Agreement: m.Agreement, Line: m.Line, Delta: m.Delta,
			Converted: converted, Owned: scale(converted, stake.Share), Pair: classification{Status: "pending"},
		}
	}
	p.Imports = imports
	p.Status = "gathered"
	return ""
}

type classification struct {
	Status, Source, Counterparty, Signer string
}

func (e *importedEntry) classify(source func(string) (classification, string)) string {
	if e.Pair.Status != "pending" {
		return "duplicate"
	}
	pair, err := source(e.Agreement)
	if err != "" {
		return err
	}
	e.Pair = pair
	return ""
}

func (p *pack) match(e *importedEntry, buyer string, amount int64, signer, officer string) string {
	if e.Pair.Status != "internal" {
		return "conflict"
	}
	other := p.Perimeter[buyer]
	if other == nil {
		return "missing"
	}
	if other.Identity.Company == p.Perimeter[e.Member].Identity.Company {
		return "domestic"
	}
	if signer == p.Preparer || signer == officer {
		return "separation"
	}
	if amount != e.Converted {
		return "mismatch"
	}
	e.Pair.Status = "matched"
	e.Pair.Counterparty = buyer
	e.Pair.Signer = signer
	return ""
}

func (c *classification) contest() string {
	if c.Status != "matched" {
		return "conflict"
	}
	c.Status = "disputed"
	return ""
}

func (c *classification) resolve(actor, officer string) string {
	if c.Status != "disputed" {
		return "conflict"
	}
	if actor != officer {
		return "denied"
	}
	c.Status = "matched"
	return ""
}

type companyTotals struct {
	Exposure, Attributable, Eliminated, Reported int64
}

func (p *pack) submit() string {
	if p.Status != "gathered" {
		return "conflict"
	}
	totals := map[string]companyTotals{}
	for _, m := range p.Perimeter {
		totals[m.Identity.Company] = companyTotals{}
	}
	for _, e := range p.Imports {
		if e.Pair.Status != "external" && e.Pair.Status != "matched" {
			return "incomplete"
		}
		company := p.Perimeter[e.Member].Identity.Company
		sum := totals[company]
		sum.Exposure += e.Converted
		sum.Attributable += e.Owned
		if e.Pair.Status == "matched" {
			sum.Eliminated += e.Owned
		}
		sum.Reported = sum.Attributable - sum.Eliminated
		totals[company] = sum
	}
	p.Totals = totals
	p.Status = "submitted"
	return ""
}

func (p *pack) void() string {
	if p.Status != "collecting" && p.Status != "gathered" {
		return "conflict"
	}
	p.Status = "void"
	return ""
}

func (p *pack) certify(actor, officer string, sign func(string, int) string) string {
	if p.Status != "submitted" {
		return "conflict"
	}
	if actor != officer {
		return "denied"
	}
	first := ""
	for id := range p.Perimeter {
		if first == "" || id < first {
			first = id
		}
	}
	if err := sign(p.Perimeter[first].Identity.Unit, len(p.Imports)); err != "" {
		return err
	}
	p.Status = "signed"
	return ""
}

func (g *group) release(id string, p *pack, day int) string {
	if p.Status != "signed" {
		return "conflict"
	}
	if day < 1 || day > 365000 {
		return "invalid"
	}
	if day <= g.LastDay {
		return "stale"
	}
	g.Releases = append(g.Releases, id)
	g.LastDay = day
	p.Number = len(g.Releases)
	p.ReleasedDay = day
	p.Status = "released"
	return ""
}

func (p *pack) variance(earlier *pack) (map[string]int64, string) {
	if earlier == nil {
		return nil, "missing"
	}
	if earlier.Status != "released" {
		return nil, "conflict"
	}
	if p.Group != earlier.Group {
		return nil, "mismatch"
	}
	if p.Number <= earlier.Number {
		return nil, "stale"
	}
	changes := map[string]int64{}
	for id, totals := range earlier.Totals {
		changes[id] = -totals.Reported
	}
	for id, totals := range p.Totals {
		changes[id] += totals.Reported
	}
	return changes, ""
}
