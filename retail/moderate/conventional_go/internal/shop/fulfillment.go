package shop

import "sort"

func quote(price, units int) int {
	total := price * units
	if units >= 10 {
		return (total*90 + 50) / 100
	}
	return total
}

func (s *Store) fulfill(c Command) string {
	if c.Op == "advance" {
		return s.advance(c.Day)
	}
	o, ok := s.Orders[c.ID]
	if !ok {
		return "unknown_order"
	}
	if c.Op == "hold" || c.Op == "release" {
		if o.Status != "paid" || s.Holds[c.ID] == (c.Op == "hold") {
			return "conflict"
		}
		if c.Op == "hold" {
			s.Holds[c.ID] = true
		} else {
			delete(s.Holds, c.ID)
		}
		return "ok"
	}
	if o.Status != "reserved" {
		return "conflict"
	}
	if c.Op == "schedule" {
		if c.Day <= s.Day || c.Day > 365000 {
			return "invalid"
		}
		s.Deadlines[c.ID] = c.Day
		return "ok"
	}
	if c.Units <= 0 || c.Units > 10000 {
		return "invalid"
	}
	p := s.Products[o.SKU]
	if p.Stock+o.Units < c.Units {
		return "shortage"
	}
	p.Stock += o.Units - c.Units
	o.Units = c.Units
	o.Total = quote(p.Price, o.Units)
	s.Products[o.SKU] = p
	s.Orders[c.ID] = o
	s.History = append(s.History, Event{c.ID, "amend", 0})
	return "ok"
}

func (s *Store) advance(day int) string {
	if day <= s.Day || day > 365000 {
		return "invalid"
	}
	s.Day = day
	var ids []string
	for id, due := range s.Deadlines {
		if due <= day {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := ids[i], ids[j]
		if s.Deadlines[a] == s.Deadlines[b] {
			return a < b
		}
		return s.Deadlines[a] < s.Deadlines[b]
	})
	for _, id := range ids {
		o := s.Orders[id]
		o.Status = "cancelled"
		p := s.Products[o.SKU]
		p.Stock += o.Units
		s.Products[o.SKU] = p
		s.Orders[id] = o
		delete(s.Deadlines, id)
		s.History = append(s.History, Event{id, "expire", 0})
	}
	return "ok"
}
