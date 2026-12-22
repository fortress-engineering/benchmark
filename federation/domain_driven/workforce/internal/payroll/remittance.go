package payroll

type remittance struct {
	Identity, Status, Wire string
	Amount                 int64
}

func (b *register) payment(id string) (string, *remittance) {
	for key, r := range b.Runs {
		if m := r.Payments[id]; m != nil {
			return key, m
		}
	}
	return "", nil
}

func (b *register) release(id, runID, identity string, amount int64) string {
	if _, m := b.payment(id); m != nil {
		return "duplicate"
	}
	r := b.Runs[runID]
	if r == nil {
		return "missing"
	}
	return r.reserve(id, identity, amount)
}

func (s *slip) outstanding() int64 { return s.Net - s.Paid }

func (r *run) reserve(id, identity string, amount int64) string {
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
	if amount > s.outstanding()-s.Reserved {
		return "balance"
	}
	s.Reserved += amount
	r.Payments[id] = &remittance{Identity: identity, Amount: amount, Status: "pending"}
	return ""
}

func (b *register) cancel(id string) string {
	key, m := b.payment(id)
	if m == nil {
		return "missing"
	}
	if m.Status != "pending" {
		return "conflict"
	}
	b.Runs[key].Slips[m.Identity].Reserved -= m.Amount
	m.Status = "cancelled"
	return ""
}

type settlement struct {
	Final     bool
	Principal int64
}

func (b *register) confirm(id, reference string, fetch func(string) (settlement, string)) string {
	key, m := b.payment(id)
	if m == nil {
		return "missing"
	}
	if m.Status != "pending" {
		return "conflict"
	}
	for _, r := range b.Runs {
		for _, prior := range r.Payments {
			if prior.Status == "paid" && prior.Wire == reference {
				return "duplicate"
			}
		}
	}
	evidence, code := fetch(reference)
	if code != "" {
		return code
	}
	if !evidence.Final {
		return "waiting"
	}
	if evidence.Principal != m.Amount {
		return "mismatch"
	}
	s := b.Runs[key].Slips[m.Identity]
	s.Reserved -= m.Amount
	s.Paid += m.Amount
	m.Status, m.Wire = "paid", reference
	return ""
}

type totals struct{ Gross, Withheld, Paid, Outstanding, Reserved int64 }

func (r *run) totals() totals {
	var t totals
	for _, s := range r.Slips {
		t.Gross += s.Gross
		t.Withheld += s.Withheld
		t.Paid += s.Paid
		t.Outstanding += s.outstanding()
		t.Reserved += s.Reserved
	}
	return t
}

func (r *run) close() string {
	if r == nil {
		return "missing"
	}
	if r.Status != "authorized" {
		return "conflict"
	}
	if r.totals().Outstanding != 0 {
		return "balance"
	}
	r.Status = "closed"
	return ""
}
