package payroll

type Signer interface {
	SignRelease(run, mandate, unit, actor string, count int) string
}

type Clearing interface {
	Wire(id string) (Wire, string)
}

type Wire struct {
	Final     bool
	Principal int64
}

type Remittance struct {
	Run, Identity, Status, Wire string
	Amount                      int64
}

func (l *Ledger) Submit(id string) string {
	r := l.Runs[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "calculated" {
		return "conflict"
	}
	r.Status = "submitted"
	return "ok"
}

func (l *Ledger) Authorize(id, mandate, unit, actor string, signer Signer) string {
	r := l.Runs[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "submitted" {
		return "conflict"
	}
	if actor == r.Preparer {
		return "separation"
	}
	if code := signer.SignRelease(id, mandate, unit, actor, len(r.Slips)); code != "ok" {
		return code
	}
	r.Status = "authorized"
	return "ok"
}

func (l *Ledger) Release(id, run, identity string, amount int64) string {
	if l.Payments[id] != nil {
		return "duplicate"
	}
	r := l.Runs[run]
	if r == nil {
		return "missing"
	}
	if r.Status != "authorized" {
		return "conflict"
	}
	s := r.Slips[identity]
	if s == nil {
		return "missing"
	}
	if amount < 1 || amount > 1000000 {
		return "invalid"
	}
	if amount > s.Outstanding()-s.Reserved {
		return "balance"
	}
	s.Reserved += amount
	l.Payments[id] = &Remittance{Run: run, Identity: identity, Status: "pending", Amount: amount}
	return "ok"
}

func (l *Ledger) Cancel(id string) string {
	p := l.Payments[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "pending" {
		return "conflict"
	}
	l.Slip(p.Run, p.Identity).Reserved -= p.Amount
	p.Status = "cancelled"
	return "ok"
}

func (l *Ledger) Confirm(id, wireID string, clearing Clearing) string {
	p := l.Payments[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "pending" {
		return "conflict"
	}
	for _, prior := range l.Payments {
		if prior.Wire == wireID {
			return "duplicate"
		}
	}
	w, code := clearing.Wire(wireID)
	if code != "ok" {
		return code
	}
	if !w.Final {
		return "waiting"
	}
	if w.Principal != p.Amount {
		return "mismatch"
	}
	s := l.Slip(p.Run, p.Identity)
	s.Reserved -= p.Amount
	s.Paid += p.Amount
	p.Wire, p.Status = wireID, "paid"
	return "ok"
}

func (l *Ledger) Close(id string) string {
	r := l.Runs[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "authorized" {
		return "conflict"
	}
	if r.Totals().Outstanding() != 0 {
		return "balance"
	}
	r.Status = "closed"
	return "ok"
}

type Liability struct {
	Week   int
	Totals Totals
}

func (l *Ledger) Liability(company string) map[string]Liability {
	result := make(map[string]Liability)
	for id, r := range l.Runs {
		if r.Company == company && (r.Status == "authorized" || r.Status == "closed") {
			result[id] = Liability{Week: r.Week, Totals: r.Totals()}
		}
	}
	return result
}
