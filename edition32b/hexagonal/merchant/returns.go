package merchant

import "network/application"

type Order struct {
	SKU                           string
	Units, Amount, Tax, Allocated int
}

type Request struct {
	Ref, Site, Requester string
	Units                int
}

type Return struct {
	Request
	Gross, Tax                               int
	Status, Disposition, Inspector, Approver string
}

func (m *Register) Import(id, sku string, units, amount, tax int) application.Status {
	if m.Orders[id] != nil {
		return application.Duplicate
	}
	if units < 1 || units > 10000 || amount < 1 || amount > 10000000000 || tax < 0 || tax > amount {
		return application.Invalid
	}
	m.Orders[id] = &Order{SKU: sku, Units: units, Amount: amount, Tax: tax}
	return application.OK
}

// Allocate independently rounded component shares. Only accepted requests
// advance the cursor. Finance never rewinds it, even on restitution.
func (m *Register) Allocate(id string, req Request) application.Status {
	if existing := m.Returns[id]; existing != nil {
		if existing.Request != req {
			return application.Conflict
		}
		return application.OK
	}
	o := m.Orders[req.Ref]
	if o == nil {
		return application.Missing
	}
	if req.Units <= 0 {
		return application.Invalid
	}
	next := o.Allocated + req.Units
	if next > o.Units {
		return application.Shortage
	}
	share := func(component int) int { return component*next/o.Units - component*o.Allocated/o.Units }
	tax := share(o.Tax)
	gross := share(o.Amount-o.Tax) + tax
	if gross == 0 {
		return "dust"
	}
	o.Allocated = next
	m.Returns[id] = &Return{Request: req, Gross: gross, Tax: tax, Status: "authorized"}
	return application.OK
}

func (m *Register) goods(r *Return) Parcel {
	return Parcel{Order: r.Ref, Site: r.Site, SKU: m.Orders[r.Ref].SKU, Units: r.Units}
}

func (m *Register) Collect(id string, depot Depot) application.Status {
	r := m.Returns[id]
	if r == nil {
		return application.Missing
	}
	if r.Status != "authorized" {
		return application.OK
	}
	if label, ok := m.Labels[id]; ok && m.Shipments[label].Status != "delivered" {
		return application.Waiting
	}
	if status := depot.Dock(id, m.goods(r)); status != application.OK {
		return status
	}
	r.Status = "docked"
	return application.OK
}

func (m *Register) Confirm(id, actor string, depot Depot) application.Status {
	r := m.Returns[id]
	if r == nil {
		return application.Missing
	}
	if r.Status != "docked" {
		return application.Conflict
	}
	if actor == r.Requester {
		return application.Forbidden
	}
	inspection, status := depot.Lookup(id)
	if status != application.OK {
		return status
	}
	if inspection.Decision == "pending" {
		return application.Waiting
	}
	if inspection.Parcel != m.goods(r) || (inspection.Decision != "release" && inspection.Decision != "scrap") {
		return application.Disputed
	}
	if actor == inspection.Inspector {
		return application.Forbidden
	}
	r.Status = "approved"
	r.Disposition, r.Inspector, r.Approver = inspection.Decision, inspection.Inspector, actor
	return application.OK
}
