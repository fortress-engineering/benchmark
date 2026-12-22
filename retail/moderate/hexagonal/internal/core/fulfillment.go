package core

import "sort"

func quote(p Product, units int) int {
	gross := p.Price * units
	if units >= 10 {
		return (9*gross + 5) / 10
	}
	return gross
}

func (s service) revise(c Command, d State) string {
	order, found := d.Orders[c.ID]
	if !found {
		return "unknown_order"
	}
	switch c.Op {
	case "hold", "release":
		set := c.Op == "hold"
		if order.Status != "paid" || set == d.Holds[c.ID] {
			return "conflict"
		}
		s.store.Hold(c.ID, set)
	case "schedule":
		if order.Status != "reserved" {
			return "conflict"
		}
		if c.Day <= d.Day || c.Day > 365000 {
			return "invalid"
		}
		s.store.Schedule(c.ID, c.Day)
	case "amend":
		if order.Status != "reserved" {
			return "conflict"
		}
		if c.Units < 1 || c.Units > 10000 {
			return "invalid"
		}
		p := d.Products[order.SKU]
		change := order.Units - c.Units
		if p.Stock+change < 0 {
			return "shortage"
		}
		order.Units = c.Units
		order.Total = quote(p, c.Units)
		s.store.Commit(order, Event{c.ID, "amend", 0}, change)
	}
	return "ok"
}
func (s service) expire(day int, d State) string {
	if day <= d.Day || day > 365000 {
		return "invalid"
	}
	type scheduled struct {
		id  string
		due int
	}
	var pending []scheduled
	for id, due := range d.Deadlines {
		if due <= day {
			pending = append(pending, scheduled{id, due})
		}
	}
	sort.Slice(pending, func(i, j int) bool {
		x, y := pending[i], pending[j]
		return x.due < y.due || x.due == y.due && x.id < y.id
	})
	for _, e := range pending {
		order := d.Orders[e.id]
		order.Status = "cancelled"
		s.store.Schedule(e.id, 0)
		s.store.Commit(order, Event{e.id, "expire", 0}, order.Units)
	}
	s.store.SetDay(day)
	return "ok"
}
