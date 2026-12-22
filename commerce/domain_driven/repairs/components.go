package repairs

import "network/decision"

type Part struct {
	SKU, Status            string
	Units, Price, Extended int
}
type Stock interface {
	Reserve(id, site, sku string, units int) decision.Code
	Dispatch(id string) decision.Code
}

// Each ticket owns its lines. A secondary index keeps part IDs unique
// across jobs, including after withdrawal.
func (w Workshop) Add(id, ref, sku string, units, price int) decision.Code {
	if _, exists := w.PartTicket[id]; exists {
		return decision.Duplicate
	}
	t := w.Tickets[ref]
	if d := t.Require("estimated"); d != decision.OK {
		return d
	}
	if units < 1 || units > 10000 || price < 1 || price > 100000 {
		return decision.Invalid
	}
	if len(t.Lines) >= 20 {
		return "limit"
	}
	t.Lines[id] = &Part{SKU: sku, Units: units, Price: price, Extended: units * price, Status: "quoted"}
	w.PartTicket[id] = ref
	return decision.OK
}

func (w Workshop) Remove(id string) decision.Code {
	t := w.Tickets[w.PartTicket[id]]
	if d := t.Require("estimated"); d != decision.OK {
		return d
	}
	p := t.Lines[id]
	if p.Status != "quoted" {
		return decision.Conflict
	}
	p.Status = "withdrawn"
	return decision.OK
}
func (w Workshop) Reserve(id string, stock Stock) decision.Code {
	t := w.Tickets[w.PartTicket[id]]
	if d := t.Require("scheduled"); d != decision.OK {
		return d
	}
	p := t.Lines[id]
	if p.Status == "held" {
		return decision.OK
	}
	if p.Status != "quoted" {
		return decision.Conflict
	}
	if d := stock.Reserve(id, t.Site, p.SKU, p.Units); d != decision.OK {
		return d
	}
	p.Status = "held"
	return decision.OK
}

func (w Workshop) Install(id, actor string, today int, stock Stock) decision.Code {
	t := w.Tickets[w.PartTicket[id]]
	if t == nil {
		return decision.Missing
	}
	p := t.Lines[id]
	if p.Status == "installed" {
		return decision.OK
	}
	if p.Status != "held" {
		return decision.Conflict
	}
	if d := w.Shifts[t.Visit].admit(actor, today); d != decision.OK {
		return d
	}
	if d := stock.Dispatch(id); d != decision.OK {
		return d
	}
	p.Status = "installed"
	return decision.OK
}
