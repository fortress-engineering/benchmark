package charter

type Request struct{ Consumer, ID string }
type Authorization struct {
	Mandate, Unit, Holder, Role string
	Amount                      int
}
type Signature struct {
	Authorization
	Day int
}

// Journal participates in the same local commit as the registry.
type Journal interface {
	Lookup(Request) (Signature, bool)
	Append(Request, Signature)
	Visit(func(Request, Signature))
}

func (r *Registry) Sign(key Request, a Authorization) string {
	if prior, ok := r.Receipts.Lookup(key); ok {
		if prior.Authorization == a {
			return "ok"
		}
		return "disputed"
	}
	m := r.Mandates[a.Mandate]
	if m == nil {
		return "missing"
	}
	if m.Unit != a.Unit || m.Holder != a.Holder || m.Role != a.Role {
		return "denied"
	}
	if m.Status != "active" {
		return "conflict"
	}
	var parent *Mandate
	if m.Parent != "" {
		parent = r.Mandates[m.Parent]
		if parent.Status != "active" {
			return "conflict"
		}
	}
	// A child's expiry can never exceed its parent's.
	if m.Expiry < r.Today {
		return "expired"
	}
	u, code := r.operating(m.Unit)
	if code != "ok" {
		return code
	}
	if a.Holder == u.Supervisor || a.Holder == r.Companies[u.Company].Owner {
		return "separation"
	}
	if !positive(a.Amount) {
		return "invalid"
	}
	if a.Amount > u.Ceiling {
		return "ceiling"
	}
	if m.MaxCount > 0 && m.Count >= m.MaxCount {
		return "quota"
	}
	if a.Amount > m.Remaining() || parent != nil && a.Amount > parent.Remaining() {
		return "budget"
	}
	m.Spent += a.Amount
	if r.Generation == 2 {
		m.Count++
	}
	if parent != nil {
		parent.Spent += a.Amount
		parent.Count++
	}
	r.Receipts.Append(key, Signature{a, r.Today})
	return "ok"
}

func (r *Registry) Audit(id string) (map[Request]Signature, string) {
	if r.Mandates[id] == nil {
		return nil, "missing"
	}
	charged := make(map[Request]Signature)
	r.Receipts.Visit(func(k Request, s Signature) {
		if s.Mandate == id || r.Mandates[s.Mandate].Parent == id {
			charged[k] = s
		}
	})
	return charged, "ok"
}

type Usage struct{ Actors, Amount, Count int }

func (r *Registry) Usage(id string) (Usage, string) {
	if r.Units[id] == nil {
		return Usage{}, "missing"
	}
	var totals Usage
	holders := make(map[string]bool)
	r.Receipts.Visit(func(_ Request, s Signature) {
		if s.Unit == id {
			holders[s.Holder] = true
			totals.Amount += s.Amount
			totals.Count++
		}
	})
	totals.Actors = len(holders)
	return totals, "ok"
}
