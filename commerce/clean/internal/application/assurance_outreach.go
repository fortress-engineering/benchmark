package application

import "network/internal/domain"

func (a *Assurance) alert(c AssuranceCommand, p Outreach) domain.Fault {
	if a.Alerts[c.ID] != nil {
		return duplicate
	}
	i := a.Incidents[c.Ref]
	if i == nil {
		return missing
	}
	if i.Status != "active" {
		return domain.Conflict
	}
	sku, site, status, end, f := p.Bulletin(c.Key)
	if f != "" {
		return f
	}
	alert, f := i.Publish(c.Ref, c.Key, sku, site, status, end)
	if f != "" {
		return f
	}
	for _, other := range a.Alerts {
		if other.Incident == c.Ref && other.Site == site {
			return duplicate
		}
	}
	a.Alerts[c.ID] = alert
	return ""
}

func (a *Assurance) proposeNotice(c AssuranceCommand, p Outreach) domain.Fault {
	if a.Notices[c.ID] != nil {
		return duplicate
	}
	alert := a.Alerts[c.Ref]
	if alert == nil {
		return missing
	}
	i := a.Incidents[alert.Incident]
	if i.Status != "active" {
		return domain.Conflict
	}
	for _, n := range a.Notices {
		if n.Incident == alert.Incident && n.Device == c.Key {
			return duplicate
		}
	}
	if a.capture(alert.Incident, i).Compliance.Free == 0 {
		return "excess"
	}
	order, owner, status, f := p.Device(c.Key)
	if f != "" {
		return f
	}
	n, f := alert.Candidate(c.Ref, c.Key, order, owner, status, a.Today)
	if f == "" {
		a.Notices[c.ID] = n
	}
	return f
}

func (a *Assurance) followUp(c Command, p Outreach) domain.Fault {
	n := a.Notices[c.ID]
	if n == nil {
		return missing
	}
	i := a.Incidents[n.Incident]
	switch c.Op {
	case "screen":
		if n.Status != "proposed" {
			return domain.Conflict
		}
		offer, status, f := p.Progress(n.Sale)
		if f != "" {
			return f
		}
		return n.Screen(offer, status)
	case "identify":
		if n.Status != "screening" {
			return domain.Conflict
		}
		sku, f := p.OfferSKU(n.Offer)
		if f != "" {
			return f
		}
		n.Identify(*i, sku, a.Today)
		return ""
	case "acknowledge":
		return n.Acknowledge(c.Actor)
	case "escalate":
		return n.Escalate(*i, c.Actor, a.Today)
	case "verify":
		if n.Status != "acknowledged" {
			return domain.Conflict
		}
		for _, other := range a.Notices {
			if other.Incident == n.Incident && other.Ticket == c.Ref {
				return duplicate
			}
		}
		repair, f := p.Repair(c.Ref)
		if f != "" {
			return f
		}
		return n.Verify(*a.Alerts[n.Alert], c.Ref, repair)
	}
	return unknown
}
