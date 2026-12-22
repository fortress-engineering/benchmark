// Package usecase coordinates the two independent authorities. Each invocation
// works on a private aggregate which the driver commits only on success.
package usecase

import "network/group/finance/domain"

type Registry struct {
	Generation, Today int
	Companies         map[string]*domain.Company
	Units             map[string]*domain.Unit
	Mandates          map[string]*domain.Mandate
	Receipts          map[string]domain.Receipt
}

func NewRegistry() *Registry {
	return &Registry{
		Generation: 1, Today: 1,
		Companies: make(map[string]*domain.Company),
		Units:     make(map[string]*domain.Unit),
		Mandates:  make(map[string]*domain.Mandate),
		Receipts:  make(map[string]domain.Receipt),
	}
}

func (r *Registry) Company(id, owner, currency string) domain.Failure {
	if r.Companies[id] != nil {
		return domain.Duplicate
	}
	r.Companies[id] = &domain.Company{Owner: owner, Currency: currency, Status: "active"}
	return ""
}

func (r *Registry) Branch(id, company, supervisor string, ceiling int) domain.Failure {
	if r.Units[id] != nil {
		return domain.Duplicate
	}
	c := r.Companies[company]
	if c == nil {
		return domain.Missing
	}
	if c.Status != "active" {
		return domain.Conflict
	}
	if c.Owner == supervisor {
		return domain.Separation
	}
	u := &domain.Unit{Company: company, Supervisor: supervisor, Status: "active"}
	if err := u.Cap(ceiling); err != "" {
		return err
	}
	r.Units[id] = u
	return ""
}

func (r *Registry) companyStatus(id, from, to string) domain.Failure {
	c := r.Companies[id]
	if c == nil {
		return domain.Missing
	}
	return domain.Transition(&c.Status, from, to)
}

func (r *Registry) unitStatus(id, from, to string) domain.Failure {
	u := r.Units[id]
	if u == nil {
		return domain.Missing
	}
	return domain.Transition(&u.Status, from, to)
}

func (r *Registry) Cap(id string, amount int) domain.Failure {
	u := r.Units[id]
	if u == nil {
		return domain.Missing
	}
	if u.Status != "active" {
		return domain.Conflict
	}
	return u.Cap(amount)
}

func (r *Registry) activeUnit(id string) (*domain.Unit, *domain.Company, domain.Failure) {
	u := r.Units[id]
	if u == nil {
		return nil, nil, domain.Missing
	}
	c := r.Companies[u.Company]
	if u.Status != "active" || c.Status != "active" {
		return nil, nil, domain.Conflict
	}
	return u, c, ""
}

func (r *Registry) Appoint(id, actor string) domain.Failure {
	u, c, err := r.activeUnit(id)
	if err != "" {
		return err
	}
	return u.Appoint(c.Owner, actor)
}

func (r *Registry) Grant(id, signer string, grant domain.Right) domain.Failure {
	if r.Mandates[id] != nil {
		return domain.Duplicate
	}
	u, c, err := r.activeUnit(grant.Unit)
	if err != "" {
		return err
	}
	grant.Status = "active"
	grant.Spent = 0
	m := &domain.Mandate{Right: grant}
	if err := m.CheckGrant(r.Today, c.Owner, u.Supervisor, signer); err != "" {
		return err
	}
	r.Mandates[id] = m
	return ""
}

func (r *Registry) Sponsor(id, parent, actor, signer string, amount, expiry, count int) domain.Failure {
	if r.Generation < 2 {
		return "upgrade"
	}
	if r.Mandates[id] != nil {
		return domain.Duplicate
	}
	root := r.Mandates[parent]
	if root == nil {
		return domain.Missing
	}
	if err := root.CheckSponsor(r.Today); err != "" {
		return err
	}
	u, c, err := r.activeUnit(root.Unit)
	if err != "" {
		return err
	}
	m := &domain.Mandate{
		Right: domain.Right{Unit: root.Unit, Holder: actor, Role: root.Role, Budget: amount, Expiry: expiry, Status: "active"},
		Terms: domain.Terms{Parent: parent, MaxCount: count},
	}
	if err := m.CheckChild(*root, r.Today, c.Owner, u.Supervisor, signer); err != "" {
		return err
	}
	r.Mandates[id] = m
	return ""
}

func (r *Registry) Revoke(id, actor string) domain.Failure {
	m := r.Mandates[id]
	if m == nil {
		return domain.Missing
	}
	u := r.Units[m.Unit]
	return m.Revoke(actor, r.Companies[u.Company].Owner, u.Supervisor)
}

func (r *Registry) Upgrade() domain.Failure {
	if r.Generation != 1 {
		return domain.Conflict
	}
	for _, m := range r.Mandates {
		m.Terms = domain.Terms{}
	}
	for _, receipt := range r.Receipts {
		r.Mandates[receipt.Mandate].Count++
	}
	r.Generation = 2
	return ""
}

func (r *Registry) Sign(consumer, id string, s domain.Signature) domain.Failure {
	key := consumer + "/" + id
	if prior, ok := r.Receipts[key]; ok {
		if prior.Signature != s {
			return "disputed"
		}
		return ""
	}
	m := r.Mandates[s.Mandate]
	if m == nil {
		return domain.Missing
	}
	u := r.Units[m.Unit]
	parent := r.Mandates[m.Parent]
	if err := m.Authorize(s, r.Today, parent, *u, *r.Companies[u.Company]); err != "" {
		return err
	}
	m.Charge(s.Amount)
	if parent != nil {
		parent.Charge(s.Amount)
	}
	r.Receipts[key] = domain.Receipt{Signature: s, SignedDay: r.Today}
	return ""
}

func (r *Registry) Terms(id string) (domain.Terms, int, domain.Failure) {
	if r.Generation < 2 {
		return domain.Terms{}, 0, "upgrade"
	}
	m := r.Mandates[id]
	if m == nil {
		return domain.Terms{}, 0, domain.Missing
	}
	return m.Terms, m.Remaining(), ""
}

func (r *Registry) Audit(id string) (map[string]domain.Receipt, domain.Failure) {
	if r.Mandates[id] == nil {
		return nil, domain.Missing
	}
	entries := make(map[string]domain.Receipt)
	for key, s := range r.Receipts {
		if s.Mandate == id || r.Mandates[s.Mandate].Parent == id {
			entries[key] = s
		}
	}
	return entries, ""
}

type Usage struct{ Actors, Total, Count int }

func (r *Registry) Usage(unit string) (Usage, domain.Failure) {
	var usage Usage
	if r.Units[unit] == nil {
		return usage, domain.Missing
	}
	actors := make(map[string]bool)
	for _, s := range r.Receipts {
		if s.Unit != unit {
			continue
		}
		actors[s.Holder] = true
		usage.Total += s.Amount
		usage.Count++
	}
	usage.Actors = len(actors)
	return usage, ""
}

func (r *Registry) Freeze(id string) domain.Failure { return r.companyStatus(id, "active", "frozen") }
func (r *Registry) Thaw(id string) domain.Failure   { return r.companyStatus(id, "frozen", "active") }
func (r *Registry) Halt(id string) domain.Failure   { return r.unitStatus(id, "active", "halted") }
func (r *Registry) Resume(id string) domain.Failure { return r.unitStatus(id, "halted", "active") }
