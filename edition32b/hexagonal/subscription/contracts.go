package subscription

import "network/application"

type Contract struct {
	Device, Order, Owner, Status string
	Next, LastInvoice            string
	Stop                         bool
	Period
}

type Period struct {
	Plan                     string
	Cycle, Start, End, Units int
	Daily                    map[int]int
}

func (r *Register) Apply(id, serial, plan, actor string, devices Devices) application.Status {
	if r.Contracts[id] != nil {
		return application.Duplicate
	}
	p := r.Plans[plan]
	if p == nil {
		return application.Missing
	}
	if p.Status != "sealed" {
		return application.Conflict
	}
	device, status := devices.Device(serial)
	if status != application.OK {
		return status
	}
	if device.Owner != actor {
		return application.Forbidden
	}
	if !device.Active {
		return "inactive"
	}
	for _, c := range r.Contracts {
		if c.Device == serial && c.Status != "ended" && c.Status != "cancelled" {
			return application.Duplicate
		}
	}
	r.Contracts[id] = &Contract{Device: serial, Order: device.Order, Owner: actor,
		Status: "pending", Period: Period{Plan: plan}}
	return application.OK
}

func (r *Register) Activate(id string, orders Orders) application.Status {
	c := r.Contracts[id]
	if c == nil {
		return application.Missing
	}
	if c.Status != "pending" {
		return application.Conflict
	}
	order, status := orders.Entitlement(c.Order)
	if status != application.OK {
		return status
	}
	if order.SKU != r.Plans[c.Plan].SKU {
		return "mismatch"
	}
	if order.Remaining <= 0 {
		return "ineligible"
	}
	return r.start(c)
}

func (r *Register) Renew(id string, devices Devices) application.Status {
	c := r.Contracts[id]
	if c == nil {
		return application.Missing
	}
	if c.Status != "paused" || c.Stop {
		return application.Conflict
	}
	if r.Invoices[c.LastInvoice].Status != "settled" {
		return "balance"
	}
	device, status := devices.Device(c.Device)
	if status != application.OK {
		return status
	}
	if !device.Active || device.Owner != c.Owner {
		return "ineligible"
	}
	return r.start(c)
}

// Withdrawal does not revoke the tariff selected at application or change.
func (r *Register) start(c *Contract) application.Status {
	plan := c.Plan
	if c.Next != "" {
		plan = c.Next
	}
	end := r.Today + r.Plans[plan].Duration - 1
	if end >= lastDay {
		return "horizon"
	}
	c.Period = Period{Plan: plan, Cycle: c.Cycle + 1, Start: r.Today, End: end, Daily: make(map[int]int)}
	c.Next, c.Status = "", "active"
	return application.OK
}

func (r *Register) Cancel(id, actor string) application.Status {
	c := r.Contracts[id]
	if c == nil {
		return application.Missing
	}
	if c.Status != "pending" {
		return application.Conflict
	}
	if actor != c.Owner {
		return application.Forbidden
	}
	c.Status = "cancelled"
	return application.OK
}

func (r *Register) Change(id, plan, actor string) application.Status {
	c := r.Contracts[id]
	if c == nil {
		return application.Missing
	}
	if c.Status != "active" {
		return application.Conflict
	}
	if actor != c.Owner {
		return application.Forbidden
	}
	p := r.Plans[plan]
	if p == nil {
		return application.Missing
	}
	if p.Status != "sealed" {
		return application.Conflict
	}
	if plan == c.Plan || p.SKU != r.Plans[c.Plan].SKU {
		return "mismatch"
	}
	c.Next = plan
	return application.OK
}

func (r *Register) Stop(id, actor string) application.Status {
	c := r.Contracts[id]
	if c == nil {
		return application.Missing
	}
	if c.Status != "active" && c.Status != "paused" {
		return application.Conflict
	}
	if actor != c.Owner {
		return application.Forbidden
	}
	c.Stop = true
	return application.OK
}

func (r *Register) Terminate(id string) application.Status {
	c := r.Contracts[id]
	if c == nil {
		return application.Missing
	}
	if c.Status != "paused" || !c.Stop {
		return application.Conflict
	}
	c.Status = "ended"
	return application.OK
}
