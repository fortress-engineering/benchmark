package finance

import "network/wire"

type request struct {
	Mandate, Unit, Holder, Role string
	Amount                      int
}

type signature struct {
	request
	SignedDay int
}

func (m *mandate) charge(amount int) {
	m.Spent += amount
	if m.Terms != nil {
		m.Terms.Count++
	}
}

func (r *registry) sign(c wire.Command) wire.Result {
	// Service names contain no slash. Local IDs may include a prefix such as a/.
	key := c.Key + "/" + c.ID
	payload := request{Mandate: c.Ref, Unit: c.Site, Holder: c.Actor, Role: c.Kind, Amount: c.Amount}
	if prior, found := r.Signatures[key]; found {
		if prior.request != payload {
			return status("disputed")
		}
		return status("ok")
	}
	m := r.Mandates[c.Ref]
	if m == nil {
		return status("missing")
	}
	if m.Unit != c.Site || m.Holder != c.Actor || m.Role != c.Kind {
		return status("denied")
	}
	if m.Status != "active" {
		return status("conflict")
	}
	var parent *mandate
	if m.Terms != nil && m.Terms.Parent != "" {
		parent = r.Mandates[m.Terms.Parent]
		if parent.Status != "active" {
			return status("conflict")
		}
	}
	if m.Expiry < r.Today {
		return status("expired")
	}
	u := r.Units[m.Unit]
	f := r.Companies[u.Company]
	if u.Status != "active" || f.Status != "active" {
		return status("conflict")
	}
	if c.Actor == u.Supervisor || c.Actor == f.Owner {
		return status("separation")
	}
	if !positive(c.Amount) {
		return status("invalid")
	}
	if c.Amount > u.Ceiling {
		return status("ceiling")
	}
	if t := m.Terms; t != nil && t.MaxCount > 0 && t.Count >= t.MaxCount {
		return status("quota")
	}
	if c.Amount > m.Budget-m.Spent || (parent != nil && c.Amount > parent.Budget-parent.Spent) {
		return status("budget")
	}

	m.charge(c.Amount)
	if parent != nil {
		parent.charge(c.Amount)
	}
	r.Signatures[key] = signature{request: payload, SignedDay: r.Today}
	return status("ok")
}

func (r *registry) history(c wire.Command) wire.Result {
	switch c.Op {
	case "receipt":
		s, found := r.Signatures[c.Key+"/"+c.ID]
		if !found {
			return status("missing")
		}
		return row(c.ID, s.Mandate, s.Unit, s.Holder, s.Role, s.Amount, s.SignedDay)
	case "audit":
		if r.Mandates[c.ID] == nil {
			return status("missing")
		}
		records := make(map[string]string)
		for key, s := range r.Signatures {
			t := r.Mandates[s.Mandate].Terms
			if s.Mandate == c.ID || (t != nil && t.Parent == c.ID) {
				records[key] = columns(s.Mandate, s.Amount, s.SignedDay)
			}
		}
		return rows(records)
	case "usage":
		if r.Units[c.ID] == nil {
			return status("missing")
		}
		actors := make(map[string]bool)
		total, count := 0, 0
		for _, s := range r.Signatures {
			if s.Unit == c.ID {
				actors[s.Holder] = true
				total += s.Amount
				count++
			}
		}
		return row(c.ID, len(actors), total, count)
	}
	return status("unknown")
}
