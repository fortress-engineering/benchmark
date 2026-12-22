package containment

import (
	"network/decision"
	"strings"
)

type Bulletin struct {
	SKU, Site, Status string
	End               int
}
type Device struct{ Order, Owner, Status string }
type Repair struct {
	Device, Owner, Site, Bulletin, Status string
	Closed                                int
}
type Service interface {
	Bulletin(id string) (Bulletin, decision.Code)
	Device(id string) (Device, decision.Code)
	Repair(id string) (Repair, decision.Code)
}
type Sales interface {
	ExportedOffer(sale string) (string, decision.Code)
	Product(offer string) (string, decision.Code)
}

type Alert struct{ Incident, Bulletin, Site string }
type Notice struct {
	Incident, Alert, Device, Owner, Sale, Offer, Status, Ticket string
	Observed, Notified, Close                                   int
	Escalated                                                   bool
}

func (r Register) Publish(id, ref, key string, s Service) decision.Code {
	if r.Alerts[id] != nil {
		return decision.Duplicate
	}
	i := r.Incidents[ref]
	if d := i.Require("active"); d != decision.OK {
		return d
	}
	b, d := s.Bulletin(key)
	if d != decision.OK {
		return d
	}
	if b.SKU != i.SKU {
		return "mismatch"
	}
	if b.Status != "active" || b.End < i.Deadline {
		return "expired"
	}
	for _, a := range r.Alerts {
		if a.Incident == ref && a.Site == b.Site {
			return decision.Duplicate
		}
	}
	r.Alerts[id] = &Alert{Incident: ref, Bulletin: key, Site: b.Site}
	return decision.OK
}

func (r Register) Propose(id, alert, device string, today int, s Service) decision.Code {
	if r.Notices[id] != nil {
		return decision.Duplicate
	}
	a := r.Alerts[alert]
	if a == nil {
		return decision.Missing
	}
	if d := r.Incidents[a.Incident].Require("active"); d != decision.OK {
		return d
	}
	for _, n := range r.Notices {
		if n.Incident == a.Incident && n.Device == device {
			return decision.Duplicate
		}
	}
	if r.Compliance(a.Incident, today).Free < 1 {
		return "excess"
	}
	v, d := s.Device(device)
	if d != decision.OK {
		return d
	}
	sale, ok := strings.CutPrefix(v.Order, "S~")
	if v.Status != "active" || !ok {
		return "excluded"
	}
	r.Notices[id] = &Notice{Incident: a.Incident, Alert: alert, Device: device, Owner: v.Owner, Sale: sale, Observed: today, Status: "proposed"}
	return decision.OK
}

func (n *Notice) Require(status string) decision.Code {
	if n == nil {
		return decision.Missing
	}
	if n.Status != status {
		return decision.Conflict
	}
	return decision.OK
}

func (n *Notice) Screen(s Sales) decision.Code {
	if d := n.Require("proposed"); d != decision.OK {
		return d
	}
	offer, d := s.ExportedOffer(n.Sale)
	if d != decision.OK {
		return d
	}
	n.Offer, n.Status = offer, "screening"
	return decision.OK
}

func (r Register) Identify(id string, today int, s Sales) decision.Code {
	n := r.Notices[id]
	if d := n.Require("screening"); d != decision.OK {
		return d
	}
	sku, d := s.Product(n.Offer)
	if d != decision.OK {
		return d
	}
	if sku == r.Incidents[n.Incident].SKU {
		n.Status, n.Notified = "notified", today
	} else {
		n.Status = "excluded"
	}
	return decision.OK
}

func (n *Notice) Acknowledge(actor string) decision.Code {
	if d := n.Require("notified"); d != decision.OK {
		return d
	}
	if actor != n.Owner {
		return decision.Forbidden
	}
	n.Status = "acknowledged"
	return decision.OK
}

func (r Register) Verify(id, ticket string, s Service) decision.Code {
	n := r.Notices[id]
	if d := n.Require("acknowledged"); d != decision.OK {
		return d
	}
	for _, other := range r.Notices {
		if other.Incident == n.Incident && other.Ticket == ticket {
			return decision.Duplicate
		}
	}
	proof, d := s.Repair(ticket)
	if d != decision.OK {
		return d
	}
	a := r.Alerts[n.Alert]
	if proof.Device != n.Device || proof.Owner != n.Owner || proof.Bulletin != a.Bulletin || proof.Site != a.Site {
		return "mismatch"
	}
	if proof.Status != "closed" {
		return decision.Waiting
	}
	n.Ticket, n.Close, n.Status = ticket, proof.Closed, "remedied"
	return decision.OK
}

func (r Register) Escalate(id, actor string, today int) decision.Code {
	n := r.Notices[id]
	if n == nil {
		return decision.Missing
	}
	if n.Status != "notified" && n.Status != "acknowledged" {
		return decision.Conflict
	}
	i := r.Incidents[n.Incident]
	if actor != i.Coordinator {
		return decision.Forbidden
	}
	if today <= i.Deadline {
		return "early"
	}
	if n.Escalated {
		return decision.Duplicate
	}
	n.Escalated = true
	return decision.OK
}
