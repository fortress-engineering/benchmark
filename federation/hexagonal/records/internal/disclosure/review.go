package disclosure

type Request struct {
	Document, Recipient, Kind, Status string
	Expiry, Views, Used               int
}

func (r *Request) outstanding() bool {
	return r.Status == "requested" || r.Status == "reviewed" || r.Status == "active"
}

func (a *Archive) Request(id, doc, actor, kind string, day, views int) string {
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
	if actor == v.Custodian {
		return "separation"
	}
	if kind != "full" && kind != "summary" {
		return "invalid"
	}
	if day < a.Today || day > d.Until || day > 365000 || views < 1 || views > 10 {
		return "invalid"
	}
	a.Requests[id] = &Request{Document: doc, Recipient: actor, Kind: kind, Expiry: day, Views: views, Status: "requested"}
	return ""
}

func (a *Archive) custodial(id, actor, status string) (*Request, string) {
	r := a.Requests[id]
	if r == nil {
		return nil, "missing"
	}
	if r.Status != status {
		return nil, "conflict"
	}
	if actor != a.Vaults[a.Documents[r.Document].Vault].Custodian {
		return nil, "denied"
	}
	return r, ""
}

func (a *Archive) Reject(id, actor string) string {
	r, failure := a.custodial(id, actor, "requested")
	if failure != "" {
		return failure
	}
	r.Status = "rejected"
	return ""
}

func (a *Archive) Review(id, actor string) string {
	r, failure := a.custodial(id, actor, "requested")
	if failure != "" {
		return failure
	}
	if a.Today > r.Expiry {
		return "expired"
	}
	r.Status = "reviewed"
	return ""
}

func (a *Archive) Sign(id, actor, mandate string, charter Charter) string {
	r := a.Requests[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "reviewed" {
		return "conflict"
	}
	if a.Today > r.Expiry {
		return "expired"
	}
	v := a.Vaults[a.Documents[r.Document].Vault]
	if actor == r.Recipient || actor == v.Custodian {
		return "separation"
	}
	if failure := charter.SignAudit(id, mandate, actor, v.Unit, r.Views); failure != "" {
		return failure
	}
	r.Status = "active"
	return ""
}

func (a *Archive) Revoke(id, actor string) string {
	r, failure := a.custodial(id, actor, "active")
	if failure != "" {
		return failure
	}
	r.Status = "revoked"
	return ""
}

func (a *Archive) Expire(id string) string {
	r := a.Requests[id]
	if r == nil {
		return "missing"
	}
	if !r.outstanding() {
		return "conflict"
	}
	if a.Today <= r.Expiry {
		return "early"
	}
	r.Status = "expired"
	return ""
}

type Ticket struct {
	Request string
	Day     int
}

func (a *Archive) View(id, ref, actor string) string {
	if a.Tickets[id] != nil {
		return "duplicate"
	}
	r := a.Requests[ref]
	if r == nil {
		return "missing"
	}
	if r.Status != "active" {
		return "conflict"
	}
	if r.Recipient != actor {
		return "denied"
	}
	if a.Today > r.Expiry {
		return "expired"
	}
	r.Used++
	if r.Used == r.Views {
		r.Status = "spent"
	}
	a.Tickets[id] = &Ticket{Request: ref, Day: a.Today}
	return ""
}

func (a *Archive) Audit(doc string) map[string]*Ticket {
	if a.Documents[doc] == nil {
		return nil
	}
	audit := map[string]*Ticket{}
	for id, t := range a.Tickets {
		if a.Requests[t.Request].Document == doc {
			audit[id] = t
		}
	}
	return audit
}
