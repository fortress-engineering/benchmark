package records

import (
	"strconv"
	"strings"

	"network/wire"
)

type request struct {
	Document, Recipient, Kind, Status string
	Expiry, Views, Used               int
}

type ticket struct {
	Request string
	Day     int
}

// Date expiry alone does not release a request's disposal block.
func (r *request) pending() bool {
	return r.Status == "requested" || r.Status == "reviewed" || r.Status == "active"
}

func (a *archive) request(c wire.Command) wire.Result {
	if a.Requests[c.ID] != nil {
		return result("duplicate")
	}
	d := a.Documents[c.Ref]
	if d == nil {
		return result("missing")
	}
	v := a.Vaults[d.Vault]
	if d.Status != "stored" || v.Status != "open" {
		return result("conflict")
	}
	if c.Actor == v.Custodian {
		return result("separation")
	}
	if c.Kind != "full" && c.Kind != "summary" {
		return result("invalid")
	}
	if c.Day < a.Today || c.Day > d.Until || c.Day > 365000 || c.Units < 1 || c.Units > 10 {
		return result("invalid")
	}
	a.Requests[c.ID] = &request{Document: c.Ref, Recipient: c.Actor, Kind: c.Kind,
		Expiry: c.Day, Views: c.Units, Status: "requested"}
	return result("ok")
}

func (a *archive) review(c wire.Command, call wire.Call) wire.Result {
	req := a.Requests[c.ID]
	if req == nil {
		return result("missing")
	}
	v := a.Vaults[a.Documents[req.Document].Vault]
	switch c.Op {
	case "access":
		return row(c.ID, "%s:%s:%s:%d:%d:%d:%s", req.Document, req.Recipient, req.Kind, req.Expiry, req.Views, req.Used, req.Status)
	case "reject", "review":
		if req.Status != "requested" {
			return result("conflict")
		}
		if v.Custodian != c.Actor {
			return result("denied")
		}
		if c.Op == "reject" {
			req.Status = "rejected"
			return result("ok")
		}
		if a.Today > req.Expiry {
			return result("expired")
		}
		req.Status = "reviewed"
	case "sign":
		if req.Status != "reviewed" {
			return result("conflict")
		}
		if a.Today > req.Expiry {
			return result("expired")
		}
		if c.Actor == v.Custodian || c.Actor == req.Recipient {
			return result("separation")
		}
		reply := call("charter", wire.Command{Op: "sign", ID: c.ID, Ref: c.Ref, Actor: c.Actor,
			Site: v.Unit, Key: "disclosure", Kind: "audit", Amount: req.Views})
		if reply.Code != "ok" {
			return reply
		}
		req.Status = "active"
	case "revoke":
		if req.Status != "active" {
			return result("conflict")
		}
		if v.Custodian != c.Actor {
			return result("denied")
		}
		req.Status = "revoked"
	case "expire":
		if !req.pending() {
			return result("conflict")
		}
		if a.Today <= req.Expiry {
			return result("early")
		}
		req.Status = "expired"
	}
	return result("ok")
}

func (a *archive) issue(c wire.Command) wire.Result {
	if a.Tickets[c.ID] != nil {
		return result("duplicate")
	}
	req := a.Requests[c.Ref]
	if req == nil {
		return result("missing")
	}
	if req.Status != "active" {
		return result("conflict")
	}
	if req.Recipient != c.Actor {
		return result("denied")
	}
	if a.Today > req.Expiry {
		return result("expired")
	}
	req.Used++
	if req.Used == req.Views {
		req.Status = "spent"
	}
	a.Tickets[c.ID] = &ticket{Request: c.Ref, Day: a.Today}
	return result("ok")
}

func (a *archive) read(c wire.Command) wire.Result {
	t := a.Tickets[c.ID]
	if t == nil {
		return result("missing")
	}
	req := a.Requests[t.Request]
	if req.Recipient != c.Actor {
		return result("denied")
	}
	if a.Today != t.Day {
		return result("expired")
	}
	if req.Status != "active" && req.Status != "spent" {
		return result("conflict")
	}
	d := a.Documents[req.Document]
	if req.Kind == "full" {
		return rows(map[string]string{c.ID: d.Payload})
	}
	return d.summary()
}

// Recompute the summary from the vault's copy, even if the filing has
// since been superseded. Protocol 2 adds a trailing item ID.
func (d *document) summary() wire.Result {
	totals := make(schedules)
	segments := strings.Split(d.Payload, ";")
	for _, segment := range segments[1:] {
		parts := strings.Split(segment, ",")
		if len(parts) != 3+d.Protocol {
			return result("corrupt")
		}
		a, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return result("corrupt")
		}
		b, err := strconv.ParseInt(parts[3], 10, 64)
		if err != nil {
			return result("corrupt")
		}
		totals.add(parts[0], a, b)
	}
	return totals.rows()
}
