// Package usecase coordinates private working copies of each authority.
// All peer dependencies are expressed in terms of business facts.
package usecase

import "network/group/reporting/domain"

type Signature struct {
	ID, Mandate, Unit, Actor, Consumer, Role string
	Amount                                   int
}

type Signer interface {
	Sign(request Signature) domain.Failure
}

type RevenueSources interface {
	Signer
	Unit(id string) (company, status string, err domain.Failure)
	Valuation(source domain.Source) (amount int, status string, err domain.Failure)
	Receipt(id, consumer string) domain.Failure
}

type Journal struct {
	Schema, Today, Closed int
	OpenCut               string
	Books                 map[string]*domain.Book
	Agreements            map[string]*domain.Agreement
	Lines                 map[string]*domain.Line
	Cuts                  map[string]*domain.Cut
	Movements             map[string]*domain.Movement
	Proposals             map[string]*domain.Proposal
}

func NewJournal() *Journal {
	return &Journal{Schema: 1, Today: 1,
		Books:      make(map[string]*domain.Book),
		Agreements: make(map[string]*domain.Agreement),
		Lines:      make(map[string]*domain.Line),
		Cuts:       make(map[string]*domain.Cut),
		Movements:  make(map[string]*domain.Movement),
		Proposals:  make(map[string]*domain.Proposal)}
}

type Recognition struct {
	*Journal
	Sources RevenueSources
}

func (r Recognition) Book(id, unit, controller string) domain.Failure {
	if r.Books[id] != nil {
		return domain.Duplicate
	}
	company, status, err := r.Sources.Unit(unit)
	if err != "" {
		return err
	}
	if status != "active" {
		return domain.Conflict
	}
	r.Books[id] = &domain.Book{Unit: unit, Company: company, Controller: controller, Status: "open"}
	return ""
}

func (r Recognition) Advance(day int) domain.Failure {
	if day <= r.Today {
		return "stale"
	}
	if day > 365000 {
		return domain.Invalid
	}
	r.Today = day
	return ""
}

func (r Recognition) Acquire(id, book, maker string, source domain.Source) domain.Failure {
	if r.Agreements[id] != nil {
		return domain.Duplicate
	}
	b := r.Books[book]
	if b == nil {
		return domain.Missing
	}
	if b.Status != "open" {
		return domain.Conflict
	}
	if !source.Valid() {
		return domain.Invalid
	}
	for _, a := range r.Agreements {
		if a.Status != "void" && a.Source == source {
			return domain.Duplicate
		}
	}
	if b.Controller == maker {
		return "separation"
	}
	amount, status, err := r.Sources.Valuation(source)
	if err != "" {
		return err
	}
	if source.Kind == "transfer" && status != "final" {
		return "waiting"
	}
	if !domain.Positive(amount) {
		return domain.Invalid
	}
	r.Agreements[id] = &domain.Agreement{
		Contract: domain.Contract{Book: book, Maker: maker, Status: "draft", Source: source},
		Original: amount, Price: domain.Price{Current: amount, Revision: 1},
	}
	return ""
}

// Only outstanding obligations participate in allocation or recognition.
func (r Recognition) obligations(id string) map[string]*domain.Line {
	lines := make(map[string]*domain.Line)
	for key, l := range r.Lines {
		if l.Agreement == id && l.Status != "removed" && l.Status != "void" {
			lines[key] = l
		}
	}
	return lines
}

func (r Recognition) Cancel(id, actor string) domain.Failure {
	a := r.Agreements[id]
	if a == nil {
		return domain.Missing
	}
	return a.Cancel(actor, r.obligations(id))
}

func (r Recognition) Split(id, agreement, kind string, price, start, duration int) domain.Failure {
	if r.Lines[id] != nil {
		return domain.Duplicate
	}
	a := r.Agreements[agreement]
	if a == nil {
		return domain.Missing
	}
	if a.Status != "draft" {
		return domain.Conflict
	}
	line := &domain.Line{Agreement: agreement, Price: price, Start: start, End: start + duration - 1, Kind: kind, Status: "planned"}
	if !line.Valid(r.Closed) {
		return domain.Invalid
	}
	if len(r.obligations(agreement)) >= 32 {
		return "limit"
	}
	r.Lines[id] = line
	return ""
}

func (r Recognition) Remove(id string) domain.Failure {
	l := r.Lines[id]
	if l == nil {
		return domain.Missing
	}
	if l.Status != "planned" || r.Agreements[l.Agreement].Status != "draft" {
		return domain.Conflict
	}
	l.Status = "removed"
	return ""
}

func (r Recognition) Submit(id string) domain.Failure {
	a := r.Agreements[id]
	if a == nil {
		return domain.Missing
	}
	if a.Status != "draft" {
		return domain.Conflict
	}
	lines := r.obligations(id)
	if err := domain.Allocate(a.Original, lines); err != "" {
		return err
	}
	a.Status = "submitted"
	for _, l := range lines {
		l.Status = "awaiting"
	}
	return ""
}

func (r Recognition) Authorize(id, mandate, actor string) domain.Failure {
	a := r.Agreements[id]
	if a == nil {
		return domain.Missing
	}
	if a.Status != "submitted" {
		return domain.Conflict
	}
	if r.OpenCut != "" {
		return "pending"
	}
	b := r.Books[a.Book]
	if actor != b.Controller {
		return "denied"
	}
	lines := r.obligations(id)
	for _, l := range lines {
		if l.Start <= r.Closed {
			return "closed"
		}
	}
	req := Signature{ID: id, Mandate: mandate, Unit: b.Unit, Actor: actor, Consumer: "recognition", Role: "report", Amount: a.Original}
	if err := r.Sources.Sign(req); err != "" {
		return err
	}
	a.Status = "active"
	for _, l := range lines {
		l.Status = "live"
	}
	return ""
}

func (r Recognition) Return(id string) domain.Failure {
	a := r.Agreements[id]
	if a == nil {
		return domain.Missing
	}
	if a.Status != "submitted" {
		return domain.Conflict
	}
	err := r.Sources.Receipt(id, "recognition")
	if err == "" {
		return "signed"
	}
	if err != "missing" {
		return err
	}
	a.Status = "draft"
	for _, l := range r.obligations(id) {
		l.Status, l.Allocation = "planned", 0
	}
	return ""
}

func (r Recognition) Deliver(id string, day int) domain.Failure {
	l := r.Lines[id]
	if l == nil {
		return domain.Missing
	}
	return l.Deliver(day, r.Today, r.Closed, r.OpenCut != "")
}

func (r Recognition) Position(id string) (current, sealed int, err domain.Failure) {
	a := r.Agreements[id]
	if a == nil {
		return 0, 0, domain.Missing
	}
	for _, l := range r.obligations(id) {
		sealed += l.Sealed
	}
	return a.Current, sealed, ""
}
