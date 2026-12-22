package payroll

import "network/group/workforce/internal/payroll/model"

type Charter interface {
	Authorize(run, mandate, unit, actor string, count int) string
}
type Treasury interface {
	Wire(id string) (principal int64, status, err string)
}

func (l *Ledger) Calculate(run string) string {
	job := l.Runs[run]
	if job == nil {
		return "missing"
	}
	if job.Status != "collecting" {
		return "conflict"
	}
	work := map[string][]model.Work{}
	for _, c := range l.Sources {
		if c.Run == run && c.Status == "included" {
			if l.Profiles[c.Identity].Status != "active" {
				return "blocked"
			}
			work[c.Identity] = append(work[c.Identity], c.Work)
		}
	}
	if len(work) == 0 {
		return "empty"
	}
	job.Slips = map[string]*model.Slip{}
	for id, hours := range work {
		job.Slips[id] = model.Calculate(hours, l.Profiles[id].Election)
	}
	job.Status = "calculated"
	return ""
}

func (l *Ledger) Reopen(id string) string {
	r := l.Runs[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "calculated" {
		return "conflict"
	}
	r.Slips = nil
	r.Status = "collecting"
	return ""
}

func (l *Ledger) Void(id string) string {
	r := l.Runs[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "calculated" && r.Status != "collecting" {
		return "conflict"
	}
	r.Status = "void"
	return ""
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
	return ""
}

func (l *Ledger) Authorize(id, mandate, unit, actor string, c Charter) string {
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
	if err := c.Authorize(id, mandate, unit, actor, len(r.Slips)); err != "" {
		return err
	}
	r.Status = "authorized"
	return ""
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
	if amount > s.Outstanding()-l.Payments.Reserved(run, identity) {
		return "balance"
	}
	l.Payments[id] = &model.Payment{Run: run, Identity: identity, Status: "pending", Amount: amount}
	return ""
}

func (l *Ledger) Cancel(id string) string {
	p := l.Payments[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "pending" {
		return "conflict"
	}
	p.Status = "cancelled"
	return ""
}

func (l *Ledger) Confirm(id, wire string, t Treasury) string {
	p := l.Payments[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "pending" {
		return "conflict"
	}
	if l.Payments.Used(wire) {
		return "duplicate"
	}
	principal, status, err := t.Wire(wire)
	if err != "" {
		return err
	}
	if status != "final" {
		return "waiting"
	}
	if principal != p.Amount {
		return "mismatch"
	}
	p.Wire, p.Status = wire, "paid"
	l.Runs[p.Run].Slips[p.Identity].Paid += p.Amount
	return ""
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
	return ""
}

type Liability struct {
	Week                            int
	Outstanding, Reserved, Withheld int64
}

func (l *Ledger) Liabilities(company string) map[string]Liability {
	result := map[string]Liability{}
	for id, r := range l.Runs {
		if r.Company == company && (r.Status == "authorized" || r.Status == "closed") {
			t := r.Totals()
			result[id] = Liability{r.Week, t.Outstanding(), l.Payments.Reserved(id, ""), t.Withheld}
		}
	}
	return result
}
