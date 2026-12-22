// Package returns retains the frozen commercial terms and the customer's
// rights to a refund. Physical stock belongs to the warehouse.
package returns

import "network/decision"

type Entitlement struct {
	SKU                     string
	Units, Gross, Tax, Used int
}

func (e Entitlement) Remaining() int { return e.Units - e.Used }

type Value struct{ Gross, Tax int }

// Allocate contiguous units, rounding net and tax separately. The cursor
// advances only on success and never retreats, even after restitution.
func (e *Entitlement) allocate(units int) (Value, decision.Code) {
	if units <= 0 {
		return Value{}, decision.Invalid
	}
	if units > e.Remaining() {
		return Value{}, "shortage"
	}
	share := func(amount int) int {
		return amount*(e.Used+units)/e.Units - amount*e.Used/e.Units
	}
	tax := share(e.Tax)
	gross := share(e.Gross-e.Tax) + tax
	if gross == 0 {
		return Value{}, "dust"
	}
	e.Used += units
	return Value{Gross: gross, Tax: tax}, decision.OK
}

type Portfolio struct {
	Orders map[string]*Entitlement
	Claims map[string]*Claim
}

func New() Portfolio {
	return Portfolio{Orders: make(map[string]*Entitlement), Claims: make(map[string]*Claim)}
}

func (p Portfolio) Import(id, sku string, units, gross, tax int) decision.Code {
	if p.Orders[id] != nil {
		return decision.Duplicate
	}
	if units < 1 || units > 10000 || gross < 1 || gross > 10000000000 || tax < 0 || tax > gross {
		return decision.Invalid
	}
	p.Orders[id] = &Entitlement{SKU: sku, Units: units, Gross: gross, Tax: tax}
	return decision.OK
}

func (p Portfolio) Request(id string, terms Request) decision.Code {
	if old := p.Claims[id]; old != nil {
		if old.Request != terms {
			return decision.Conflict
		}
		return decision.OK
	}
	e := p.Orders[terms.Order]
	if e == nil {
		return decision.Missing
	}
	v, d := e.allocate(terms.Units)
	if d != decision.OK {
		return d
	}
	p.Claims[id] = &Claim{Request: terms, SKU: e.SKU, Value: v, Status: "authorized"}
	return decision.OK
}
