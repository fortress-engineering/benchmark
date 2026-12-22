package metering

import "network/decision"

type Register struct {
	Catalog     Catalog
	Contracts   map[string]*Contract
	Readings    map[string]*Reading
	Corrections map[string]Correction
}

func New() Register {
	return Register{Catalog: NewCatalog(), Contracts: map[string]*Contract{}, Readings: map[string]*Reading{}, Corrections: map[string]Correction{}}
}

type Contract struct {
	Device, Order, Owner, Status, Plan, Next, LastInvoice string
	Stop                                                  bool
	Cycle
}

type Device struct {
	Owner, Order string
	Active       bool
}
type InstalledBase interface {
	Device(serial string) (Device, decision.Code)
}
type Merchant interface {
	Entitlement(order string) (sku string, remaining int, d decision.Code)
}
type Invoices interface {
	Settled(id string) bool
}

func (r Register) Apply(id, serial, plan, actor string, base InstalledBase) decision.Code {
	if r.Contracts[id] != nil {
		return decision.Duplicate
	}
	if d := r.Catalog.Plans[plan].require("sealed"); d != decision.OK {
		return d
	}
	device, d := base.Device(serial)
	if d != decision.OK {
		return d
	}
	if device.Owner != actor {
		return decision.Forbidden
	}
	if !device.Active {
		return "inactive"
	}
	for _, c := range r.Contracts {
		if c.Device == serial && (c.Status == "pending" || c.Status == "active" || c.Status == "paused") {
			return decision.Duplicate
		}
	}
	r.Contracts[id] = &Contract{Device: serial, Order: device.Order, Owner: actor, Status: "pending", Plan: plan}
	return decision.OK
}

func (c *Contract) require(status string) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != status {
		return decision.Conflict
	}
	return decision.OK
}

func (c *Contract) Cancel(actor string) decision.Code {
	if d := c.require("pending"); d != decision.OK {
		return d
	}
	if c.Owner != actor {
		return decision.Forbidden
	}
	c.Status = "cancelled"
	return decision.OK
}

func (r Register) Activate(id string, today int, merchant Merchant) decision.Code {
	c := r.Contracts[id]
	if d := c.require("pending"); d != decision.OK {
		return d
	}
	sku, remaining, d := merchant.Entitlement(c.Order)
	if d != decision.OK {
		return d
	}
	p := r.Catalog.Plans[c.Plan]
	if p.SKU != sku {
		return "mismatch"
	}
	if remaining <= 0 {
		return "ineligible"
	}
	return c.start(c.Plan, p.Duration, today)
}

func (c *Contract) start(plan string, duration, today int) decision.Code {
	end := today + duration - 1
	if end >= 365000 {
		return "horizon"
	}
	c.Cycle = Cycle{Number: c.Number + 1, Start: today, End: end, Daily: map[int]int{}}
	c.Status, c.Plan, c.Next = "active", plan, ""
	return decision.OK
}

func (r Register) Change(id, plan, actor string) decision.Code {
	c := r.Contracts[id]
	if d := c.require("active"); d != decision.OK {
		return d
	}
	if c.Owner != actor {
		return decision.Forbidden
	}
	p := r.Catalog.Plans[plan]
	if d := p.require("sealed"); d != decision.OK {
		return d
	}
	if plan == c.Plan || p.SKU != r.Catalog.Plans[c.Plan].SKU {
		return "mismatch"
	}
	c.Next = plan
	return decision.OK
}

func (c *Contract) StopRenewals(actor string) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "active" && c.Status != "paused" {
		return decision.Conflict
	}
	if c.Owner != actor {
		return decision.Forbidden
	}
	c.Stop = true
	return decision.OK
}

func (r Register) Renew(id string, today int, invoices Invoices, base InstalledBase) decision.Code {
	c := r.Contracts[id]
	if d := c.require("paused"); d != decision.OK {
		return d
	}
	if c.Stop {
		return decision.Conflict
	}
	if !invoices.Settled(c.LastInvoice) {
		return "balance"
	}
	device, d := base.Device(c.Device)
	if d != decision.OK {
		return d
	}
	if !device.Active || device.Owner != c.Owner {
		return "ineligible"
	}
	plan := c.Plan
	if c.Next != "" {
		plan = c.Next
	}
	return c.start(plan, r.Catalog.Plans[plan].Duration, today)
}

func (c *Contract) Terminate() decision.Code {
	if d := c.require("paused"); d != decision.OK {
		return d
	}
	if !c.Stop {
		return decision.Conflict
	}
	c.Status = "ended"
	return decision.OK
}
