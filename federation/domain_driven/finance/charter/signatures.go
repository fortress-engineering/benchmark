package charter

type signature struct {
	Mandate, Unit, Holder, Role string
	Amount                      int
}

type receipt struct {
	signature
	SignedDay int
}

func (r *register) visitReceipts(visit func(consumer, id string, rec receipt)) {
	for consumer, receipts := range r.Receipts {
		for id, rec := range receipts {
			visit(consumer, id, rec)
		}
	}
}

func (m *mandate) parent() string {
	if m.Terms == nil {
		return ""
	}
	return m.Terms.Parent
}

func (m *mandate) remaining() int { return m.Budget - m.Spent }

func (m *mandate) charge(amount int) {
	m.Spent += amount
	if m.Terms != nil {
		m.Terms.Count++
	}
}

func (r *register) sign(consumer, id string, s signature) string {
	history := r.Receipts[consumer]
	if prior, found := history[id]; found {
		if prior.signature == s {
			return "ok"
		}
		return "disputed"
	}
	m := r.Mandates[s.Mandate]
	if m == nil {
		return "missing"
	}
	if m.Unit != s.Unit || m.Holder != s.Holder || m.Role != s.Role {
		return "denied"
	}
	if m.Status != "active" {
		return "conflict"
	}
	var parent *mandate
	if m.parent() != "" {
		parent = r.Mandates[m.parent()]
		if parent.Status != "active" {
			return "conflict"
		}
	}
	// Child expiry cannot exceed the root's expiry.
	if m.Expiry < r.Today {
		return "expired"
	}
	o, code := r.office(m.Unit)
	if code != "ok" {
		return code
	}
	if o.principal(s.Holder) {
		return "separation"
	}
	if !positive(s.Amount) {
		return "invalid"
	}
	if s.Amount > o.Ceiling {
		return "ceiling"
	}
	if t := m.Terms; t != nil && t.MaxCount > 0 && t.Count >= t.MaxCount {
		return "quota"
	}
	if s.Amount > m.remaining() || (parent != nil && s.Amount > parent.remaining()) {
		return "budget"
	}

	m.charge(s.Amount)
	if parent != nil {
		parent.charge(s.Amount)
	}
	if history == nil {
		history = make(map[string]receipt)
		r.Receipts[consumer] = history
	}
	history[id] = receipt{s, r.Today}
	return "ok"
}
