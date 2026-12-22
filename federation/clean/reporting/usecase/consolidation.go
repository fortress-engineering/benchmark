package usecase

import "network/group/reporting/domain"

type GroupSources interface {
	Signer
	Owner(book string) (unit, company string, err domain.Failure)
	Roll(cut string) (map[string]domain.RollItem, domain.Failure)
	Origin(agreement string) (domain.Source, domain.Failure)
}

type Register struct {
	Groups  map[string]*domain.Group
	Members map[string]*domain.Member
	Packs   map[string]*domain.Pack
}

func NewRegister() *Register {
	return &Register{
		Groups:  make(map[string]*domain.Group),
		Members: make(map[string]*domain.Member),
		Packs:   make(map[string]*domain.Pack)}
}

type Consolidation struct {
	*Register
	Sources GroupSources
}

func (c Consolidation) Group(id, officer, currency string) domain.Failure {
	if c.Groups[id] != nil {
		return domain.Duplicate
	}
	c.Groups[id] = &domain.Group{Officer: officer, Currency: currency}
	return ""
}

func (c Consolidation) Member(id, group, book string, share int) domain.Failure {
	if c.Members[id] != nil {
		return domain.Duplicate
	}
	if c.Groups[group] == nil {
		return domain.Missing
	}
	for _, m := range c.Members {
		if m.Group == group && m.Book == book {
			return domain.Duplicate
		}
	}
	m := &domain.Member{Group: group, Status: "active"}
	if err := m.Stake(share); err != "" {
		return err
	}
	unit, company, err := c.Sources.Owner(book)
	if err != "" {
		return err
	}
	m.Book, m.Unit, m.Company = book, unit, company
	c.Members[id] = m
	return ""
}

func (c Consolidation) Open(id, group, cut, actor string) domain.Failure {
	if c.Packs[id] != nil {
		return domain.Duplicate
	}
	g := c.Groups[group]
	if g == nil {
		return domain.Missing
	}
	for _, p := range c.Packs {
		if p.Group == group && p.Cut == cut && p.Status != "void" {
			return domain.Duplicate
		}
	}
	if actor == g.Officer {
		return "separation"
	}
	included := make(map[string]*domain.Participation)
	for key, m := range c.Members {
		if m.Group == group && m.Status == "active" {
			included[key] = &domain.Participation{Affiliation: m.Affiliation}
		}
	}
	if len(included) == 0 {
		return "empty"
	}
	c.Packs[id] = &domain.Pack{Group: group, Cut: cut, Preparer: actor, Status: "collecting", Perimeter: included}
	return ""
}

type ReportingPack struct {
	*domain.Pack
	id      string
	group   *domain.Group
	service Consolidation
}

func (c Consolidation) Pack(id string) (ReportingPack, domain.Failure) {
	p := c.Packs[id]
	if p == nil {
		return ReportingPack{}, domain.Missing
	}
	return ReportingPack{Pack: p, id: id, group: c.Groups[p.Group], service: c}, ""
}

func (p ReportingPack) Gather() domain.Failure {
	if err := p.CanGather(); err != "" {
		return err
	}
	roll, err := p.service.Sources.Roll(p.Cut)
	if err != "" {
		return err
	}
	return p.Pack.Gather(roll)
}

func (p ReportingPack) Classify(entry string) domain.Failure {
	e, err := p.Entry(entry)
	if err != "" {
		return err
	}
	if e.Status != "pending" {
		return domain.Duplicate
	}
	source, err := p.service.Sources.Origin(e.Agreement)
	if err != "" {
		return err
	}
	e.Classify(source)
	return ""
}

func (p ReportingPack) Match(entry, member, actor string, amount int) domain.Failure {
	return p.Pack.Match(entry, member, actor, p.group.Officer, amount)
}

func (p ReportingPack) Resolve(entry, actor string) domain.Failure {
	return p.Pack.Resolve(entry, actor, p.group.Officer)
}

func (p ReportingPack) Report() (map[string]domain.Total, domain.Failure) {
	switch p.Status {
	case "submitted", "signed", "released":
		return p.Totals, ""
	default:
		return nil, domain.Conflict
	}
}

func (p ReportingPack) Certify(mandate, actor string) domain.Failure {
	if p.Status != "submitted" {
		return domain.Conflict
	}
	if actor != p.group.Officer {
		return "denied"
	}
	req := Signature{ID: p.id, Mandate: mandate, Unit: p.SigningUnit(), Actor: actor,
		Consumer: "consolidation", Role: "audit", Amount: max(1, len(p.Imports))}
	if err := p.service.Sources.Sign(req); err != "" {
		return err
	}
	p.Status = "signed"
	return ""
}

func (p ReportingPack) Release(day int) domain.Failure {
	return p.Pack.Release(p.group, day)
}

type Release struct {
	Pack, Cut string
	Day       int
}

func (c Consolidation) Archive(group string) (map[int]Release, domain.Failure) {
	if c.Groups[group] == nil {
		return nil, domain.Missing
	}
	archive := make(map[int]Release)
	for id, p := range c.Packs {
		if p.Group == group && p.Status == "released" {
			archive[p.Number] = Release{id, p.Cut, p.ReleasedDay}
		}
	}
	return archive, ""
}

func (p ReportingPack) Variance(earlier string) (map[string]int, domain.Failure) {
	if p.Status != "released" {
		return nil, domain.Conflict
	}
	prev := p.service.Packs[earlier]
	if prev == nil {
		return nil, domain.Missing
	}
	return p.Pack.Variance(*prev)
}
