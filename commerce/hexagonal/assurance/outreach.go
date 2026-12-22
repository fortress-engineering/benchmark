package assurance

import "network/application"

type Alert struct {
	Incident, Bulletin, Site string
}

func (o *Office) Alert(id, ref, key string, service Service) application.Status {
	if o.Alerts[id] != nil {
		return application.Duplicate
	}
	i := o.Incidents[ref]
	if s := i.active(); s != application.OK {
		return s
	}
	b, s := service.Bulletin(key)
	if s != application.OK {
		return s
	}
	if b.SKU != i.SKU {
		return "mismatch"
	}
	if !b.Active || b.End < i.Deadline {
		return "expired"
	}
	for _, a := range o.Alerts {
		if a.Incident == ref && a.Site == b.Site {
			return application.Duplicate
		}
	}
	o.Alerts[id] = &Alert{Incident: ref, Bulletin: key, Site: b.Site}
	return application.OK
}

type Notice struct {
	Alert, Device, Owner, Sale, Offer, Status, Ticket, Grant string
	Observed, Notified, CloseDay                             int
	Escalated                                                bool
}

func (o *Office) incidentOf(n *Notice) string {
	return o.Alerts[n.Alert].Incident
}

func (o *Office) Notice(id, ref, serial string, service Service) application.Status {
	if o.Notices[id] != nil {
		return application.Duplicate
	}
	a := o.Alerts[ref]
	if a == nil {
		return application.Missing
	}
	if s := o.Incidents[a.Incident].active(); s != application.OK {
		return s
	}
	for _, n := range o.Notices {
		if n.Device == serial && o.incidentOf(n) == a.Incident {
			return application.Duplicate
		}
	}
	if o.Compliance(a.Incident).Free == 0 {
		return "excess"
	}
	d, s := service.Device(serial)
	if s != application.OK {
		return s
	}
	if !d.Active || d.Sale == "" {
		return "excluded"
	}
	o.Notices[id] = &Notice{Alert: ref, Device: serial, Owner: d.Owner, Sale: d.Sale, Observed: o.Today, Status: "proposed"}
	return application.OK
}

func (n *Notice) require(status string) application.Status {
	if n == nil {
		return application.Missing
	}
	if n.Status != status {
		return application.Conflict
	}
	return application.OK
}

func (n *Notice) Screen(sales Sales) application.Status {
	if s := n.require("proposed"); s != application.OK {
		return s
	}
	sale, s := sales.Progress(n.Sale)
	if s != application.OK {
		return s
	}
	if !sale.Exported {
		return application.Waiting
	}
	n.Status, n.Offer = "screening", sale.Offer
	return application.OK
}

func (o *Office) Identify(id string, sales Sales) application.Status {
	n := o.Notices[id]
	if s := n.require("screening"); s != application.OK {
		return s
	}
	sku, s := sales.OfferSKU(n.Offer)
	if s != application.OK {
		return s
	}
	if sku == o.Incidents[o.incidentOf(n)].SKU {
		n.Status, n.Notified = "notified", o.Today
	} else {
		n.Status = "excluded"
	}
	return application.OK
}

func (n *Notice) Acknowledge(actor string) application.Status {
	if s := n.require("notified"); s != application.OK {
		return s
	}
	if actor != n.Owner {
		return application.Forbidden
	}
	n.Status = "acknowledged"
	return application.OK
}

func (o *Office) Verify(id, ticket string, service Service) application.Status {
	n := o.Notices[id]
	if s := n.require("acknowledged"); s != application.OK {
		return s
	}
	a := o.Alerts[n.Alert]
	for _, other := range o.Notices {
		if other.Ticket == ticket && o.incidentOf(other) == a.Incident {
			return application.Duplicate
		}
	}
	repair, s := service.Repair(ticket)
	if s != application.OK {
		return s
	}
	if repair.Device != n.Device || repair.Owner != n.Owner || repair.Site != a.Site || repair.Bulletin != a.Bulletin {
		return "mismatch"
	}
	if !repair.Closed {
		return application.Waiting
	}
	n.Status, n.Ticket, n.CloseDay = "remedied", ticket, repair.CloseDay
	return application.OK
}

func (o *Office) Escalate(id, actor string) application.Status {
	n := o.Notices[id]
	if n == nil {
		return application.Missing
	}
	if n.Status != "notified" && n.Status != "acknowledged" {
		return application.Conflict
	}
	i := o.Incidents[o.incidentOf(n)]
	if actor != i.Coordinator {
		return application.Forbidden
	}
	if o.Today <= i.Deadline {
		return "early"
	}
	if n.Escalated {
		return application.Duplicate
	}
	n.Escalated = true
	return application.OK
}
