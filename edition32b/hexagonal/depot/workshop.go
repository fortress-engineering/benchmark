package depot

import "network/application"

func (d *Depot) Reserve(id string, stock Stockroom) application.Status {
	p := d.Parts[id]
	if p == nil {
		return application.Missing
	}
	if p.Status == "held" {
		return application.OK
	}
	t := d.Tickets[p.Ticket]
	if p.Status != "quoted" || t.Status != "scheduled" {
		return application.Conflict
	}
	if s := stock.Reserve(id, t.Site, p.SKU, p.Units); s != application.OK {
		return s
	}
	p.Status = "held"
	return application.OK
}

func (d *Depot) canWork(t *Ticket, actor string) application.Status {
	if s := t.require("scheduled"); s != application.OK {
		return s
	}
	shift := d.Shifts[t.Visit]
	if shift.Technician != actor {
		return application.Forbidden
	}
	if d.Today < shift.Day {
		return "early"
	}
	return application.OK
}

func (d *Depot) Install(id, actor string, stock Stockroom) application.Status {
	p := d.Parts[id]
	if p == nil {
		return application.Missing
	}
	if p.Status == "installed" {
		return application.OK
	}
	if p.Status != "held" {
		return application.Conflict
	}
	if s := d.canWork(d.Tickets[p.Ticket], actor); s != application.OK {
		return s
	}
	if s := stock.Dispatch(id); s != application.OK {
		return s
	}
	p.Status = "installed"
	return application.OK
}

func (d *Depot) Complete(id, actor string) application.Status {
	t := d.Tickets[id]
	if s := d.canWork(t, actor); s != application.OK {
		return s
	}
	for _, line := range t.Parts {
		p := d.Parts[line]
		if p.Status != "installed" && p.Status != "withdrawn" {
			return "parts"
		}
	}
	t.Status = "repaired"
	if t.Recall != "" {
		d.Recalls[t.Recall].Applied[t.Device] = true
	} else {
		v := d.Devices[t.Device]
		v.Claims++
		v.Remaining -= t.Agreed.Benefit
	}
	return application.OK
}
