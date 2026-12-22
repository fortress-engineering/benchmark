package finance

import "network/wire"

type mandate struct {
	Unit, Holder, Role string
	Budget, Expiry     int
	Status             string
	Spent              int
	Terms              *terms `json:",omitempty"`
}

// Generation one has no Terms object. A root in generation two stores
// all three fields even when its count is zero and its limit is unlimited.
type terms struct {
	Parent          string
	MaxCount, Count int
}

func (r *registry) upgrade() wire.Result {
	if r.Generation != 1 {
		return status("conflict")
	}
	for _, m := range r.Mandates {
		m.Terms = &terms{}
	}
	for _, s := range r.Signatures {
		r.Mandates[s.Mandate].Terms.Count++
	}
	r.Generation = 2
	return status("ok")
}

func (r *registry) grant(c wire.Command) wire.Result {
	if r.Mandates[c.ID] != nil {
		return status("duplicate")
	}
	u := r.Units[c.Ref]
	if u == nil {
		return status("missing")
	}
	f := r.Companies[u.Company]
	if u.Status != "active" || f.Status != "active" {
		return status("conflict")
	}
	if c.Key != u.Supervisor {
		return status("denied")
	}
	if c.Actor == c.Key || c.Actor == f.Owner {
		return status("separation")
	}
	switch c.Kind {
	case "release", "receive", "inspect", "procure", "report", "employ", "ship", "refund", "audit":
	default:
		return status("invalid")
	}
	if !positive(c.Amount) || !date(c.Day) || c.Day < r.Today {
		return status("invalid")
	}
	m := &mandate{Unit: c.Ref, Holder: c.Actor, Role: c.Kind, Budget: c.Amount, Expiry: c.Day, Status: "active"}
	if r.Generation == 2 {
		m.Terms = &terms{}
	}
	r.Mandates[c.ID] = m
	return status("ok")
}

func (r *registry) sponsor(c wire.Command) wire.Result {
	if r.Generation != 2 {
		return status("upgrade")
	}
	if r.Mandates[c.ID] != nil {
		return status("duplicate")
	}
	root := r.Mandates[c.Ref]
	if root == nil {
		return status("missing")
	}
	if root.Status != "active" || root.Terms.Parent != "" {
		return status("conflict")
	}
	if root.Expiry < r.Today {
		return status("expired")
	}
	u := r.Units[root.Unit]
	f := r.Companies[u.Company]
	if u.Status != "active" || f.Status != "active" {
		return status("conflict")
	}
	if c.Key != root.Holder {
		return status("denied")
	}
	if c.Actor == c.Key || c.Actor == f.Owner || c.Actor == u.Supervisor {
		return status("separation")
	}
	if !positive(c.Amount) || c.Day < r.Today || c.Day > root.Expiry || c.Units < 1 || c.Units > 1000 {
		return status("invalid")
	}
	r.Mandates[c.ID] = &mandate{
		Unit: root.Unit, Holder: c.Actor, Role: root.Role, Budget: c.Amount, Expiry: c.Day, Status: "active",
		Terms: &terms{Parent: c.Ref, MaxCount: c.Units},
	}
	return status("ok")
}

func (r *registry) revoke(c wire.Command) wire.Result {
	m := r.Mandates[c.ID]
	if m == nil {
		return status("missing")
	}
	if m.Status != "active" {
		return status("conflict")
	}
	u := r.Units[m.Unit]
	if c.Actor != u.Supervisor && c.Actor != r.Companies[u.Company].Owner {
		return status("denied")
	}
	m.Status = "revoked"
	return status("ok")
}

func (r *registry) describe(c wire.Command) wire.Result {
	if c.Op == "terms" && r.Generation != 2 {
		return status("upgrade")
	}
	m := r.Mandates[c.ID]
	if m == nil {
		return status("missing")
	}
	if c.Op == "permit" {
		return row(c.ID, m.Unit, m.Holder, m.Role, m.Budget, m.Expiry, m.Status, m.Spent)
	}
	t := m.Terms
	return row(c.ID, t.Parent, t.MaxCount, t.Count, m.Budget-m.Spent)
}
