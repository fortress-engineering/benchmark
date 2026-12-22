// Package books manages performance commitments. All methods operate on a private
// working copy. The caller publishes it only after a successful command.
package books

// Sources are observations at acquisition time. There is no pricing dependency
// on subsequent collections or settlement activity.
type Sources interface {
	ReceivableBase(sale string) (int64, string)
	InvoiceTotal(invoice string) (int64, string)
	Principal(transfer string) (amount int64, final bool, failure string)
}

type Charter interface {
	Unit(id string) (company string, active bool, failure string)
	SignReport(id, mandate, unit, controller string, original int64) string
	Signed(id string) (bool, string)
}

type Book struct{ Unit, Company, Controller, Status string }
type Agreement struct{ Book, Kind, Key, Maker, Status string }
type Price struct {
	Original, Current int64
	Revision          int
}
type Line struct {
	Agreement    string
	Price        int64
	Start, End   int
	Kind, Status string
	Allocation   int64
	Delivery     int
	Sealed       int64
}
type Proposal struct {
	Agreement, Actor string
	Amount           int64
	Revision         int
	Status           string
}

// Facts retain their representation across the change in consideration policy.
type Facts struct {
	Schema, Today, Closed int
	OpenCut               string
	Books                 map[string]*Book
	Agreements            map[string]*Agreement
	Lines                 map[string]*Line
	Cuts                  map[string]*Cut
	Entries               map[string]*Entry
	Proposals             map[string]*Proposal
}

type Ledger struct {
	Facts
	Prices map[string]*Price
}

func New() *Ledger {
	return &Ledger{
		Facts: Facts{Schema: 1, Today: 1,
			Books: map[string]*Book{}, Agreements: map[string]*Agreement{},
			Lines: map[string]*Line{}, Cuts: map[string]*Cut{},
			Entries: map[string]*Entry{}, Proposals: map[string]*Proposal{},
		},
		Prices: map[string]*Price{},
	}
}

func (l *Ledger) Register(id, unit, controller string, charter Charter) string {
	if l.Books[id] != nil {
		return "duplicate"
	}
	company, active, failure := charter.Unit(unit)
	if failure != "" {
		return failure
	}
	if !active {
		return "conflict"
	}
	l.Books[id] = &Book{unit, company, controller, "open"}
	return ""
}

func (l *Ledger) Lock(id string, lock bool) string {
	b := l.Books[id]
	if b == nil {
		return "missing"
	}
	if lock && b.Status == "open" {
		b.Status = "locked"
		return ""
	}
	if !lock && b.Status == "locked" {
		b.Status = "open"
		return ""
	}
	return "conflict"
}

func (l *Ledger) Advance(day int) string {
	if day <= l.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	l.Today = day
	return ""
}

func (l *Ledger) Acquire(id, book, key, kind, maker string, sources Sources) string {
	if l.Agreements[id] != nil {
		return "duplicate"
	}
	b := l.Books[book]
	if b == nil {
		return "missing"
	}
	if b.Status != "open" {
		return "conflict"
	}
	if kind != "trade" && kind != "term" && kind != "transfer" {
		return "invalid"
	}
	for _, a := range l.Agreements {
		if a.Kind == kind && a.Key == key && a.Status != "void" {
			return "duplicate"
		}
	}
	if maker == b.Controller {
		return "separation"
	}
	var value int64
	var failure string
	switch kind {
	case "trade":
		value, failure = sources.ReceivableBase(key)
	case "term":
		value, failure = sources.InvoiceTotal(key)
	case "transfer":
		var final bool
		value, final, failure = sources.Principal(key)
		if failure == "" && !final {
			return "waiting"
		}
	}
	if failure != "" {
		return failure
	}
	if value < 1 || value > 1000000 {
		return "invalid"
	}
	l.Agreements[id] = &Agreement{book, kind, key, maker, "draft"}
	l.Prices[id] = &Price{Original: value, Current: value, Revision: 1}
	return ""
}

func (l *Ledger) Cancel(id, actor string) string {
	a := l.Agreements[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "draft" {
		return "conflict"
	}
	if actor != a.Maker {
		return "denied"
	}
	a.Status = "void"
	for _, line := range l.Lines {
		if line.Agreement == id && line.Status == "planned" {
			line.Status = "void"
		}
	}
	return ""
}

func (l *Ledger) Split(id, agreement string, price int64, day, duration int, kind string) string {
	if l.Lines[id] != nil {
		return "duplicate"
	}
	a := l.Agreements[agreement]
	if a == nil {
		return "missing"
	}
	if a.Status != "draft" {
		return "conflict"
	}
	end := day + duration - 1
	if price < 1 || price > 1000000 || day <= l.Closed || day > 365000 ||
		duration < 1 || duration > 365 || end > 365000 || (kind != "straight" && kind != "point") {
		return "invalid"
	}
	count := 0
	for _, line := range l.Lines {
		if line.Agreement == agreement && line.Status != "removed" {
			count++
		}
	}
	if count >= 32 {
		return "limit"
	}
	l.Lines[id] = &Line{Agreement: agreement, Price: price, Start: day, End: end, Kind: kind, Status: "planned"}
	return ""
}

func (l *Ledger) Remove(id string) string {
	line := l.Lines[id]
	if line == nil {
		return "missing"
	}
	if line.Status != "planned" || l.Agreements[line.Agreement].Status != "draft" {
		return "conflict"
	}
	line.Status = "removed"
	return ""
}

func (l *Ledger) Submit(id string) string {
	a := l.Agreements[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "draft" {
		return "conflict"
	}
	if failure := l.allocate(id, l.Prices[id].Original); failure != "" {
		return failure
	}
	a.Status = "submitted"
	for _, line := range l.Lines {
		if line.Agreement == id && line.Status == "planned" {
			line.Status = "awaiting"
		}
	}
	return ""
}

func (l *Ledger) Authorize(id, mandate, actor string, charter Charter) string {
	a := l.Agreements[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "submitted" {
		return "conflict"
	}
	if l.OpenCut != "" {
		return "pending"
	}
	b := l.Books[a.Book]
	if b.Controller != actor {
		return "denied"
	}
	for _, line := range l.Lines {
		if line.Agreement == id && line.Status == "awaiting" && line.Start <= l.Closed {
			return "closed"
		}
	}
	if failure := charter.SignReport(id, mandate, b.Unit, actor, l.Prices[id].Original); failure != "" {
		return failure
	}
	a.Status = "active"
	for _, line := range l.Lines {
		if line.Agreement == id && line.Status == "awaiting" {
			line.Status = "live"
		}
	}
	return ""
}

func (l *Ledger) Return(id string, charter Charter) string {
	a := l.Agreements[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "submitted" {
		return "conflict"
	}
	signed, failure := charter.Signed(id)
	if failure != "" {
		return failure
	}
	if signed {
		return "signed"
	}
	a.Status = "draft"
	for _, line := range l.Lines {
		if line.Agreement == id && line.Status == "awaiting" {
			line.Status = "planned"
			line.Allocation = 0
		}
	}
	return ""
}

func (l *Ledger) Deliver(id string, day int) string {
	line := l.Lines[id]
	if line == nil {
		return "missing"
	}
	if line.Status != "live" {
		return "conflict"
	}
	if l.OpenCut != "" {
		return "pending"
	}
	if line.Kind != "point" {
		return "mismatch"
	}
	if day < line.Start || day > line.End || day > l.Today || day <= l.Closed {
		return "invalid"
	}
	line.Status = "delivered"
	line.Delivery = day
	return ""
}
