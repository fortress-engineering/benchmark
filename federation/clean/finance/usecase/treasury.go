package usecase

import "network/group/finance/domain"

type Directory interface {
	Unit(id string) (company, status string, err domain.Failure)
	Sign(id string, request domain.Signature) domain.Failure
}

type dispatch func(id string, payment domain.Payment) domain.Failure

type Clearing interface {
	Commit(id string, payment domain.Payment) domain.Failure
	Find(id string, payment domain.Payment) domain.Failure
	Reverse(id string, payment domain.Payment) domain.Failure
	Record(id string) (domain.Payment, string, domain.Failure)
}

type Ledger struct {
	Today      int
	Pockets    map[string]*domain.Pocket
	Deposits   map[string]domain.Deposit
	Facilities map[string]*domain.Facility
	Transfers  map[string]*domain.Transfer
}

func NewLedger() *Ledger {
	return &Ledger{Today: 1,
		Pockets: make(map[string]*domain.Pocket), Deposits: make(map[string]domain.Deposit),
		Facilities: make(map[string]*domain.Facility), Transfers: make(map[string]*domain.Transfer)}
}

type Treasury struct {
	*Ledger
	Directory Directory
	Clearing  Clearing
}

func (t Treasury) Pocket(id, unit, channel string) domain.Failure {
	if t.Pockets[id] != nil {
		return domain.Duplicate
	}
	company, status, err := t.Directory.Unit(unit)
	if err != "" {
		return err
	}
	if status != "active" {
		return domain.Conflict
	}
	t.Pockets[id] = &domain.Pocket{Unit: unit, Company: company, Channel: channel, Status: "open"}
	return ""
}

func (t Treasury) Deposit(id, pocket string, amount int) domain.Failure {
	if _, exists := t.Deposits[id]; exists {
		return domain.Duplicate
	}
	p := t.Pockets[pocket]
	if p == nil {
		return domain.Missing
	}
	if err := p.Deposit(amount); err != "" {
		return err
	}
	t.Deposits[id] = domain.Deposit{Pocket: pocket, Amount: amount}
	return ""
}

func (t Treasury) pocketStatus(id, from, to string) domain.Failure {
	p := t.Pockets[id]
	if p == nil {
		return domain.Missing
	}
	return domain.Transition(&p.Status, from, to)
}

func (t Treasury) Corridor(id, source, target string, limit, rate int) domain.Failure {
	if t.Facilities[id] != nil {
		return domain.Duplicate
	}
	from, to := t.Pockets[source], t.Pockets[target]
	if from == nil || to == nil {
		return domain.Missing
	}
	if from.Company == to.Company {
		return "domestic"
	}
	if from.Channel != to.Channel {
		return "mismatch"
	}
	for _, f := range t.Facilities {
		if f.Source == source && f.Target == target {
			return domain.Duplicate
		}
	}
	f := &domain.Facility{Source: source, Target: target, Status: "active"}
	if err := f.Amend(limit, rate); err != "" {
		return err
	}
	t.Facilities[id] = f
	return ""
}

func (t Treasury) Amend(id string, limit, rate int) domain.Failure {
	f := t.Facilities[id]
	if f == nil {
		return domain.Missing
	}
	return f.Amend(limit, rate)
}

func (t Treasury) facilityStatus(id, from, to string) domain.Failure {
	f := t.Facilities[id]
	if f == nil {
		return domain.Missing
	}
	return domain.Transition(&f.Status, from, to)
}

func (t Treasury) Draft(id, facility, maker string, principal, expiry int) domain.Failure {
	if t.Transfers[id] != nil {
		return domain.Duplicate
	}
	f := t.Facilities[facility]
	if f == nil {
		return domain.Missing
	}
	w, err := domain.Draft(facility, *f, maker, principal, expiry, t.Today)
	if err != "" {
		return err
	}
	t.Transfers[id] = w
	return ""
}

func (t Treasury) Balance() map[string]domain.Balance {
	totals := make(map[string]domain.Balance)
	for _, p := range t.Pockets {
		b := totals[p.Company]
		b.Cash += p.Cash
		b.Reserved += p.Reserved
		b.Incoming += p.Incoming
		b.Blocked += p.Blocked
		totals[p.Company] = b
	}
	return totals
}

type Execution struct {
	domain.Settlement
	id       string
	treasury Treasury
}

func (t Treasury) Execution(id string) (Execution, domain.Failure) {
	w := t.Transfers[id]
	if w == nil {
		return Execution{}, domain.Missing
	}
	f := t.Facilities[w.Facility]
	s := domain.Settlement{Wire: w, Route: f, Source: t.Pockets[f.Source], Target: t.Pockets[f.Target]}
	return Execution{Settlement: s, id: id, treasury: t}, ""
}

func (e Execution) Approve() domain.Failure {
	w := e.Wire
	if w.Status != "held" {
		return domain.Conflict
	}
	req := domain.Signature{Mandate: w.Mandate, Unit: e.Source.Unit, Holder: w.Approver, Role: "release", Amount: w.Principal}
	if err := e.treasury.Directory.Sign(e.id, req); err != "" {
		return err
	}
	w.Status = "ready"
	return ""
}

func (e Execution) dispatch(send dispatch) domain.Failure {
	if e.Wire.Status != "pending" {
		return domain.Conflict
	}
	err := send(e.id, e.Payment())
	if err != "" && err != "rejected" {
		return err
	}
	e.RecordDecision(err == "rejected")
	return ""
}

func (e Execution) Receive(mandate, actor string) domain.Failure {
	if err := e.Wire.CheckRecipient(actor); err != "" {
		return err
	}
	req := domain.Signature{Mandate: mandate, Unit: e.Target.Unit, Holder: actor, Role: "receive", Amount: e.Wire.Principal}
	if err := e.treasury.Directory.Sign("a/"+e.id, req); err != "" {
		return err
	}
	e.Accept()
	return ""
}

func (e Execution) Dispute(actor string) domain.Failure {
	if err := e.Wire.CheckRecipient(actor); err != "" {
		return err
	}
	e.Wire.Status = "contested"
	return ""
}

func (e Execution) Reverse() domain.Failure {
	if e.Wire.Status != "recalling" {
		return domain.Conflict
	}
	if err := e.treasury.Clearing.Reverse(e.id, e.Payment()); err != "" {
		return err
	}
	e.Compensate()
	return ""
}

func (e Execution) Reconcile() (string, domain.Failure) {
	payment, status, err := e.treasury.Clearing.Record(e.id)
	switch err {
	case "missing":
		status = "absent"
	case "":
		if payment != e.Payment() || status == "absent" {
			return "", "mismatch"
		}
	default:
		return "", err
	}
	if !e.Wire.Consistent(status) {
		return "", "mismatch"
	}
	return status, ""
}

func (t Treasury) Suspend(id string) domain.Failure { return t.pocketStatus(id, "open", "suspended") }
func (t Treasury) Reopen(id string) domain.Failure  { return t.pocketStatus(id, "suspended", "open") }
func (t Treasury) Stop(id string) domain.Failure    { return t.facilityStatus(id, "active", "stopped") }
func (t Treasury) Start(id string) domain.Failure   { return t.facilityStatus(id, "stopped", "active") }

func (e Execution) Hold(mandate, actor string) domain.Failure {
	return e.Reserve(e.treasury.Today, mandate, actor)
}
func (e Execution) Submit() domain.Failure {
	return domain.Transition(&e.Wire.Status, "ready", "pending")
}
func (e Execution) Transmit() domain.Failure { return e.dispatch(e.treasury.Clearing.Commit) }
func (e Execution) Locate() domain.Failure   { return e.dispatch(e.treasury.Clearing.Find) }
func (e Execution) Uphold() domain.Failure {
	return domain.Transition(&e.Wire.Status, "contested", "posted")
}
func (e Execution) Recall() domain.Failure {
	return domain.Transition(&e.Wire.Status, "contested", "recalling")
}
