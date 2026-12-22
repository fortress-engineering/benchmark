package entity

import "maps"

type Warranty struct {
	Order, Clerk, Agent, Status string
	Units, Until                int
}

// ExchangeLog treats an expired authorization as allocated until withdrawn.
// Replacement consumes its allocation permanently.
type ExchangeLog struct {
	records map[string]Warranty
}

func (e ExchangeLog) Lookup(key string) Warranty {
	return e.records[key]
}

func (e ExchangeLog) Snapshot() map[string]Warranty {
	return maps.Clone(e.records)
}

func (e ExchangeLog) allocated(id string) int {
	used := 0
	for _, w := range e.records {
		if w.Order == id && w.Status != "void" {
			used += w.Units
		}
	}
	return used
}

func (e *ExchangeLog) Issue(key, id, clerk string, sale Sale, units, until, today int) string {
	if sale.Phase != "shipped" {
		return "conflict"
	}
	if key == "" || clerk == "" {
		return "invalid"
	}
	if _, exists := e.records[key]; exists {
		return "duplicate"
	}
	if until <= today || until > 365000 {
		return "invalid"
	}
	if units <= 0 || units > sale.Quantity-e.allocated(id) {
		return "capacity"
	}
	if e.records == nil {
		e.records = make(map[string]Warranty)
	}
	e.records[key] = Warranty{Order: id, Clerk: clerk, Units: units, Until: until, Status: "open"}
	return "ok"
}

func (e ExchangeLog) Validate(key, agent string, sale Sale, today int) string {
	w, found := e.records[key]
	if !found {
		return "missing"
	}
	if w.Status != "open" || sale.Phase != "shipped" {
		return "conflict"
	}
	if today > w.Until {
		return "expired"
	}
	if agent == "" || agent == w.Clerk {
		return "forbidden"
	}
	w.Agent, w.Status = agent, "approved"
	e.records[key] = w
	return "ok"
}

func (e ExchangeLog) Replace(key string, units int, sale Sale) string {
	w, found := e.records[key]
	if !found {
		return "missing"
	}
	if w.Status != "approved" || sale.Phase != "shipped" {
		return "conflict"
	}
	if units != w.Units {
		return "mismatch"
	}
	w.Status = "replaced"
	e.records[key] = w
	return "ok"
}

func (e ExchangeLog) Withdraw(key string) string {
	w, found := e.records[key]
	if !found {
		return "missing"
	}
	if w.Status != "open" && w.Status != "approved" {
		return "conflict"
	}
	w.Status = "void"
	e.records[key] = w
	return "ok"
}
