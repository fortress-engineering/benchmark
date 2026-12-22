package main

import (
	"strconv"
	"strings"

	"network/wire"
)

type order struct {
	SKU              string
	Units, Allocated int
	Amount, Tax      int
}

type returnCase struct {
	Ref, Site, Requester string
	Units, Gross, Tax    int
	Status, Disposition  string
	Inspector, Approver  string
	LabelID              string
}

func (m *merchantState) importOrder(c wire.Command) wire.Result {
	if m.Orders[c.ID] != nil {
		return result("duplicate")
	}
	if c.Units < 1 || c.Units > 10000 || c.Amount < 1 || c.Amount > 10_000_000_000 || c.Tax < 0 || c.Tax > c.Amount {
		return result("invalid")
	}
	m.Orders[c.ID] = &order{SKU: c.SKU, Units: c.Units, Amount: c.Amount, Tax: c.Tax}
	return result("ok")
}

func (m *merchantState) entitlement(id string) wire.Result {
	o := m.Orders[id]
	if o == nil {
		return result("missing")
	}
	return row(id, o.SKU, o.Units, o.Units-o.Allocated, o.Amount, o.Tax)
}

// Round cumulative net and tax separately so every cent is allocated exactly
// once across a full return, regardless of the size of each request.
func (o *order) share(component, units int) int {
	return component*(o.Allocated+units)/o.Units - component*o.Allocated/o.Units
}

func (m *merchantState) request(c wire.Command) wire.Result {
	if r := m.Returns[c.ID]; r != nil {
		if r.Ref != c.Ref || r.Site != c.Site || r.Units != c.Units || r.Requester != c.Actor {
			return result("conflict")
		}
		return result("ok")
	}
	o := m.Orders[c.Ref]
	if o == nil {
		return result("missing")
	}
	if c.Units <= 0 {
		return result("invalid")
	}
	if c.Units > o.Units-o.Allocated {
		return result("shortage")
	}
	tax := o.share(o.Tax, c.Units)
	gross := o.share(o.Amount-o.Tax, c.Units) + tax
	if gross == 0 {
		return result("dust")
	}
	o.Allocated += c.Units
	m.Returns[c.ID] = &returnCase{
		Ref: c.Ref, Site: c.Site, Requester: c.Actor, Units: c.Units,
		Gross: gross, Tax: tax, Status: "authorized",
	}
	return result("ok")
}

func (m *merchantState) collect(id string, call wire.Call) wire.Result {
	r := m.Returns[id]
	if r == nil {
		return result("missing")
	}
	if r.Status != "authorized" {
		return result("ok")
	}
	if r.LabelID != "" && m.Shipments[r.LabelID].Status != "delivered" {
		return result("waiting")
	}
	reply := contact(call, "warehouse", wire.Command{
		Op: "dock", ID: id, Ref: r.Ref, Site: r.Site, SKU: m.Orders[r.Ref].SKU, Units: r.Units,
	})
	if reply.Code != "ok" {
		return reply
	}
	r.Status = "docked"
	return result("ok")
}

func (m *merchantState) confirm(id, actor string, call wire.Call) wire.Result {
	r := m.Returns[id]
	if r == nil {
		return result("missing")
	}
	if r.Status != "docked" {
		return result("conflict")
	}
	if actor == r.Requester {
		return result("forbidden")
	}
	reply := contact(call, "warehouse", wire.Command{Op: "receipt", ID: id})
	if reply.Code != "ok" {
		return reply
	}
	fields := strings.Split(reply.Rows[id], ":")
	if len(fields) != 6 {
		return result("disputed")
	}
	disposition, inspector := fields[4], fields[5]
	if disposition == "pending" {
		return result("waiting")
	}
	if fields[0] != r.Ref || fields[1] != r.Site || fields[2] != m.Orders[r.Ref].SKU || fields[3] != strconv.Itoa(r.Units) {
		return result("disputed")
	}
	if inspector == actor {
		return result("forbidden")
	}
	if (disposition != "release" && disposition != "scrap") || inspector == "" || inspector == "-" {
		return result("disputed")
	}
	r.Status, r.Disposition = "approved", disposition
	r.Approver, r.Inspector = actor, inspector
	return result("ok")
}

func (m *merchantState) returnDetails(id string, version int) wire.Result {
	r := m.Returns[id]
	if r == nil {
		return result("missing")
	}
	fields := []any{r.Ref, r.Site, r.Units, r.Gross, r.Tax, r.Status}
	if version != 1 {
		fields = append(fields, r.Disposition, r.Requester, r.Inspector, r.Approver)
	}
	return row(id, fields...)
}
