package shop

import (
	"orders/internal/forms"
	"orders/internal/tables"
)

func (s *Store) spent(country string) int {
	total := 0
	for _, c := range s.Claims {
		if c.Status != "denied" && s.Routes[c.ID].Country == country {
			total += c.Points
		}
	}
	return total
}
func (s *Store) network(c Command) string {
	names := tables.Directory{}
	switch c.Op {
	case "inspect", "recover":
		return s.inspect(c)
	case "budget":
		if c.Actor == "" || c.Role != "treasury" {
			return "forbidden"
		}
		if c.Points < 1 || c.Points > 1000000000 || names.Country("en", c.Country) == "" {
			return "invalid"
		}
		if c.Points < s.spent(c.Country) {
			return "capacity"
		}
		if s.Budgets == nil {
			s.Budgets = map[string]int{}
		}
		s.Budgets[c.Country] = c.Points
	default:
		t, ok := s.Claims[c.Case]
		if !ok {
			return "unknown_case"
		}
		if c.Op == "countersign" {
			if t.Status != "audited" {
				return "conflict"
			}
			if c.Actor == "" || c.Role != "payments" || c.Actor == t.Actor || c.Actor == t.Reviewer {
				return "forbidden"
			}
			t.Status = "approved"
			s.Claims[c.Case] = t
		} else {
			if t.Status != "open" {
				return "conflict"
			}
			if t.Actor != c.Actor {
				return "forbidden"
			}
			label := names.Language(c.Locale, c.Language)
			if label == "" {
				return "language"
			}
			if s.Languages == nil {
				s.Languages = map[string]string{}
			}
			s.Languages[c.Case] = label
		}
	}
	return "ok"
}
func (s *Store) inspect(c Command) string {
	r, present := s.Inspections[c.ID]
	if c.Op == "inspect" {
		order, ok := s.Orders[c.ID]
		if !ok {
			return "unknown_order"
		}
		if order.Status != "returned" {
			return "conflict"
		}
		if c.Actor == "" || c.Role != "quality" {
			return "forbidden"
		}
		if present {
			return "duplicate"
		}
		if c.Units < 0 || c.Units > order.Units {
			return "invalid"
		}
		if s.Inspections == nil {
			s.Inspections = map[string]forms.Inspection{}
		}
		r = forms.Inspection{Inspector: c.Actor, Damaged: c.Units}
	} else {
		if !present {
			return "unknown_inspection"
		}
		if c.Actor == "" || c.Actor == r.Inspector || c.Role != "supplier" {
			return "forbidden"
		}
		if c.Units < 1 || c.Units > r.Damaged-r.Recovered {
			return "capacity"
		}
		r.Recovered += c.Units
	}
	s.Inspections[c.ID] = r
	return "ok"
}
