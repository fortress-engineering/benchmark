package domain

import "strings"

type Alert struct {
	Incident, Bulletin, Site string
}

func (i Incident) Publish(id, bulletin, sku, site, status string, end int) (*Alert, Fault) {
	if sku != i.SKU {
		return nil, "mismatch"
	}
	if status != "active" || end < i.Deadline {
		return nil, "expired"
	}
	return &Alert{Incident: id, Bulletin: bulletin, Site: site}, ""
}

type Notice struct {
	Incident, Alert, Device, Owner, Sale, Offer, Status, Ticket, Grant string
	Proposed, Notified, Close                                          int
	Escalated                                                          bool
}

func (a Alert) Candidate(id, key, order, owner, status string, today int) (*Notice, Fault) {
	sale, ok := strings.CutPrefix(order, "S~")
	if status != "active" || !ok {
		return nil, "excluded"
	}
	return &Notice{Incident: a.Incident, Alert: id, Device: key, Owner: owner, Sale: sale, Proposed: today, Status: "proposed"}, ""
}

func (n *Notice) Screen(offer, status string) Fault {
	if status != "exported" {
		return Waiting
	}
	n.Offer, n.Status = offer, "screening"
	return ""
}

func (n *Notice) Identify(i Incident, sku string, today int) {
	if sku != i.SKU {
		n.Status = "excluded"
		return
	}
	n.Status, n.Notified = "notified", today
}

func (n *Notice) Acknowledge(actor string) Fault {
	if n.Status != "notified" {
		return Conflict
	}
	if n.Owner != actor {
		return Forbidden
	}
	n.Status = "acknowledged"
	return ""
}

func (n *Notice) Escalate(i Incident, actor string, today int) Fault {
	if n.Status != "notified" && n.Status != "acknowledged" {
		return Conflict
	}
	if actor != i.Coordinator {
		return Forbidden
	}
	if today <= i.Deadline {
		return "early"
	}
	if n.Escalated {
		return "duplicate"
	}
	n.Escalated = true
	return ""
}

type RepairEvidence struct {
	Device, Owner, Site, Bulletin, Status string
	Closed                                int
}

func (n *Notice) Verify(a Alert, ticket string, r RepairEvidence) Fault {
	if r.Device != n.Device || r.Owner != n.Owner || r.Bulletin != a.Bulletin || r.Site != a.Site {
		return "mismatch"
	}
	if r.Status != "closed" {
		return Waiting
	}
	n.Status, n.Ticket, n.Close = "remedied", ticket, r.Closed
	return ""
}

type Grant struct {
	Notice, Status, Approver string
	Amount, Period           int
}

func (n *Notice) Relief(i Incident, id, notice, actor string, amount int) (*Grant, Fault) {
	if n.Status != "remedied" || i.Status != "active" {
		return nil, Conflict
	}
	if i.Severity == "advisory" {
		return nil, "excluded"
	}
	if n.Grant != "" {
		return nil, "duplicate"
	}
	if actor != i.Coordinator {
		return nil, Forbidden
	}
	if amount <= 0 || amount > i.Cap {
		return nil, Invalid
	}
	n.Grant = id
	return &Grant{Notice: notice, Status: "proposed", Amount: amount}, ""
}

func (g *Grant) Approve(i Incident, owner, actor string) Fault {
	if g.Status != "proposed" {
		return Conflict
	}
	if !i.Independent(actor) || actor == owner {
		return Forbidden
	}
	g.Status, g.Approver = "approved", actor
	return ""
}

func (g *Grant) Settle(kind, status, originator string, amount, posted int) Fault {
	if status != "settled" {
		return Waiting
	}
	if kind != "payout" || amount != g.Amount || originator != g.Approver {
		return Disputed
	}
	g.Status, g.Period = "paid", posted
	return ""
}
