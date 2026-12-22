// Package groups owns the group perimeter, imports and release history.
package groups

type Movement struct {
	Book, Agreement, Line string
	Delta                 int64
}

type BookFeed interface {
	Owner(book string) (unit, company, failure string)
	Movements(cut string) (map[string]Movement, string)
	Origin(agreement string) (kind, key, failure string)
}

type Attestation interface {
	SignAudit(pack, mandate, unit, officer string, count int) string
}

type Group struct {
	Officer, Currency string
	Releases          []string
}
type Membership struct {
	Group, Book, Unit, Company string
	Share                      int64
	Status                     string
}

type Included struct {
	Book, Unit, Company string
	Share, Rate         int64
}

type Pack struct {
	Group, Cut, Preparer, Status string
	ReleasedDay, Number          int
	Perimeter                    map[string]*Included
	Imports                      map[string]*Import
	Totals                       map[string]Total
}

type Register struct {
	Groups  map[string]*Group
	Members map[string]*Membership
	Packs   map[string]*Pack
}

func New() *Register {
	return &Register{map[string]*Group{}, map[string]*Membership{}, map[string]*Pack{}}
}

func (r *Register) Group(id, officer, currency string) string {
	if r.Groups[id] != nil {
		return "duplicate"
	}
	r.Groups[id] = &Group{Officer: officer, Currency: currency}
	return ""
}

func (r *Register) Member(id, group, book string, share int64, feed BookFeed) string {
	if r.Members[id] != nil {
		return "duplicate"
	}
	if r.Groups[group] == nil {
		return "missing"
	}
	for _, m := range r.Members {
		if m.Group == group && m.Book == book {
			return "duplicate"
		}
	}
	if share < 1 || share > 10000 {
		return "invalid"
	}
	unit, company, failure := feed.Owner(book)
	if failure != "" {
		return failure
	}
	r.Members[id] = &Membership{group, book, unit, company, share, "active"}
	return ""
}

func (r *Register) Exclude(id string, exclude bool) string {
	m := r.Members[id]
	if m == nil {
		return "missing"
	}
	if exclude && m.Status == "active" {
		m.Status = "excluded"
		return ""
	}
	if !exclude && m.Status == "excluded" {
		m.Status = "active"
		return ""
	}
	return "conflict"
}

func (r *Register) Stake(id string, share int64) string {
	m := r.Members[id]
	if m == nil {
		return "missing"
	}
	if share < 1 || share > 10000 {
		return "invalid"
	}
	m.Share = share
	return ""
}

func (r *Register) Open(id, group, cut, preparer string) string {
	if r.Packs[id] != nil {
		return "duplicate"
	}
	g := r.Groups[group]
	if g == nil {
		return "missing"
	}
	for _, p := range r.Packs {
		if p.Group == group && p.Cut == cut && p.Status != "void" {
			return "duplicate"
		}
	}
	if preparer == g.Officer {
		return "separation"
	}
	perimeter := map[string]*Included{}
	for member, m := range r.Members {
		if m.Group == group && m.Status == "active" {
			perimeter[member] = &Included{Book: m.Book, Unit: m.Unit, Company: m.Company, Share: m.Share}
		}
	}
	if len(perimeter) == 0 {
		return "empty"
	}
	r.Packs[id] = &Pack{Group: group, Cut: cut, Preparer: preparer, Status: "collecting", Perimeter: perimeter, Imports: map[string]*Import{}}
	return ""
}

func (r *Register) Rate(id, member string, rate int64) string {
	p := r.Packs[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "collecting" {
		return "conflict"
	}
	m := p.Perimeter[member]
	if m == nil {
		return "missing"
	}
	if rate < 1 || rate > 50000 {
		return "invalid"
	}
	m.Rate = rate
	return ""
}

func (r *Register) Void(id string) string {
	p := r.Packs[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "collecting" && p.Status != "gathered" {
		return "conflict"
	}
	p.Status = "void"
	return ""
}
