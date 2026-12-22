package disclosure

import "network/group/records/internal/disclosure/model"

func (a *Archive) Request(id, doc, recipient, kind string, day, views int) string {
	if a.Requests[id] != nil {
		return "duplicate"
	}
	d := a.Documents[doc]
	if d == nil {
		return "missing"
	}
	v := a.Vaults[d.Vault]
	if d.Status != "stored" || v.Status != "open" {
		return "conflict"
	}
	if recipient == v.Custodian {
		return "separation"
	}
	if kind != "full" && kind != "summary" {
		return "invalid"
	}
	if day < a.Today || day > 365000 || day > d.Until || views < 1 || views > 10 {
		return "invalid"
	}
	a.Requests[id] = &model.Request{Document: doc, Recipient: recipient, Kind: kind, Expiry: day, Views: views, Status: "requested"}
	return ""
}

func (a *Archive) VaultFor(r *model.Request) *model.Vault {
	return a.Vaults[a.Documents[r.Document].Vault]
}

func (s Service) Sign(id, actor, mandate string) string {
	r := s.Requests[id]
	if r == nil {
		return "missing"
	}
	v := s.VaultFor(r)
	if err := r.CanSign(actor, v.Custodian, s.Today); err != "" {
		return err
	}
	if err := s.Peers.Sign(id, mandate, actor, v.Unit, r.Views); err != "" {
		return err
	}
	r.Status = "active"
	return ""
}

func (a *Archive) View(id, ref, actor string) string {
	if a.Tickets[id] != nil {
		return "duplicate"
	}
	r := a.Requests[ref]
	if r == nil {
		return "missing"
	}
	ticket, err := r.Issue(ref, actor, a.Today)
	if err != "" {
		return err
	}
	a.Tickets[id] = ticket
	return ""
}

type Reading struct {
	Payload string
	Summary map[string]model.Schedule
}

func (a *Archive) Read(id, actor string) (Reading, string) {
	t := a.Tickets[id]
	if t == nil {
		return Reading{}, "missing"
	}
	r := a.Requests[t.Request]
	if err := t.Authorize(r, actor, a.Today); err != "" {
		return Reading{}, err
	}
	doc := a.Documents[r.Document]
	if r.Kind == "full" {
		return Reading{Payload: doc.Payload}, ""
	}
	summary, err := doc.Summary()
	return Reading{Summary: summary}, err
}

type AuditEntry struct {
	Request, Recipient, Kind string
	Day                      int
}

func (a *Archive) Audit(doc string) (map[string]AuditEntry, string) {
	if a.Documents[doc] == nil {
		return nil, "missing"
	}
	rows := map[string]AuditEntry{}
	for id, t := range a.Tickets {
		r := a.Requests[t.Request]
		if r.Document == doc {
			rows[id] = AuditEntry{Request: t.Request, Recipient: r.Recipient, Kind: r.Kind, Day: t.Day}
		}
	}
	return rows, ""
}

func (s Service) Decide(id, decision, actor string) string {
	r := s.Requests[id]
	if r == nil {
		return "missing"
	}
	switch decision {
	case "reject":
		return r.Reject(actor, s.VaultFor(r).Custodian)
	case "review":
		return r.Review(actor, s.VaultFor(r).Custodian, s.Today)
	case "revoke":
		return r.Revoke(actor, s.VaultFor(r).Custodian)
	case "expire":
		return r.Expire(s.Today)
	}
	return "unknown"
}
