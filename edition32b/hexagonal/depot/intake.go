package depot

import "network/application"

type Ticket struct {
	Device, Owner, Site, Recall, Status string
	Opened, ClosedDay                   int
	Covered                             bool
	Technician, Diagnosis, Visit        string
	Labor                               int
	Parts                               []string
	Agreed                              *Estimate
	Paid                                int
	Claim                               string
}

func (d *Depot) Ticket(id, serial, site, owner, recall string, source Entitlements) application.Status {
	if d.Tickets[id] != nil {
		return application.Duplicate
	}
	v := d.Devices[serial]
	if status := v.ownedBy(owner); status != application.OK {
		return status
	}
	if v.OpenTicket != "" {
		return "busy"
	}
	p := d.Policies[v.Policy]
	if recall != "" {
		if status := d.Recalls[recall].eligible(serial, p.SKU, site, d.Today); status != application.OK {
			return status
		}
	}
	e, status := source.Entitlement(v.Order)
	if status != application.OK {
		return status
	}
	if e.Remaining < d.enrolled(v.Order) {
		return "review"
	}
	covered := recall != "" || (d.Today <= v.Expiry && v.Claims < p.MaxClaims)
	d.Tickets[id] = &Ticket{Device: serial, Owner: owner, Site: site, Recall: recall, Status: "open", Opened: d.Today, Covered: covered}
	v.OpenTicket = id
	return application.OK
}

func (t *Ticket) require(status string) application.Status {
	if t == nil {
		return application.Missing
	}
	if t.Status != status {
		return application.Conflict
	}
	return application.OK
}

func (d *Depot) Diagnose(id, kind, actor string, labor int) application.Status {
	t := d.Tickets[id]
	if s := t.require("open"); s != application.OK {
		return s
	}
	if actor == t.Owner {
		return application.Forbidden
	}
	if (kind != "wear" && kind != "damage" && kind != "failure") || !positive(labor) {
		return application.Invalid
	}
	if kind == "damage" && t.Recall == "" {
		t.Covered = false
	}
	t.Diagnosis, t.Technician, t.Labor, t.Status = kind, actor, labor, "estimated"
	return application.OK
}

func (d *Depot) Cancel(id, actor string) application.Status {
	t := d.Tickets[id]
	if t == nil {
		return application.Missing
	}
	if t.Status != "open" && t.Status != "estimated" {
		return application.Conflict
	}
	if actor != t.Owner {
		return application.Forbidden
	}
	t.Status = "cancelled"
	d.Devices[t.Device].OpenTicket = ""
	return application.OK
}
