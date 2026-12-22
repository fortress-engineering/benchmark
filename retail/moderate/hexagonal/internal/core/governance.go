package core

import "orders/internal/forms"

type Network interface {
	HasMarket(country string) bool
	SetBudget(country string, points int)
	Language(locale, key string) string
	AssignLanguage(ticket, label string)
	AuditReturn(id string, record forms.Inspection)
}

func fits(d State, country string, limit, more int) bool {
	for _, x := range d.Claims {
		if x.Status != "denied" && d.Routes[x.ID].Country == country {
			limit -= x.Points
		}
	}
	return more <= limit
}
func (s service) control(c Command, d State) string {
	switch c.Op {
	case "inspect", "recover":
		return s.disposition(c, d)
	case "budget":
		switch {
		case c.Role != "treasury" || c.Actor == "":
			return "forbidden"
		case c.Points < 1 || c.Points > 1_000_000_000 || !s.store.HasMarket(c.Country):
			return "invalid"
		case !fits(d, c.Country, c.Points, 0):
			return "capacity"
		}
		s.store.SetBudget(c.Country, c.Points)
	default:
		x, found := d.Claims[c.Case]
		if !found {
			return "unknown_case"
		}
		if c.Op == "interpret" {
			if x.Status != "open" {
				return "conflict"
			}
			if x.Actor != c.Actor {
				return "forbidden"
			}
			label := s.store.Language(c.Locale, c.Language)
			if label == "" {
				return "language"
			}
			s.store.AssignLanguage(c.Case, label)
		} else {
			if x.Status != "audited" {
				return "conflict"
			}
			if c.Role != "payments" || c.Actor == x.Actor || c.Actor == x.Reviewer || c.Actor == "" {
				return "forbidden"
			}
			x.Status = "approved"
			s.store.SaveCase(c.Case, x)
		}
	}
	return "ok"
}
func (s service) disposition(c Command, d State) string {
	old, exists := d.Inspections[c.ID]
	if c.Op == "recover" {
		if !exists {
			return "unknown_inspection"
		}
		if c.Role != "supplier" || c.Actor == old.Inspector || c.Actor == "" {
			return "forbidden"
		}
		if c.Units <= 0 || old.Damaged-old.Recovered < c.Units {
			return "capacity"
		}
		old.Recovered += c.Units
		s.store.AuditReturn(c.ID, old)
		return "ok"
	}
	item, ok := d.Orders[c.ID]
	switch {
	case !ok:
		return "unknown_order"
	case item.Status != "returned":
		return "conflict"
	case c.Role != "quality" || c.Actor == "":
		return "forbidden"
	case exists:
		return "duplicate"
	case c.Units < 0 || c.Units > item.Units:
		return "invalid"
	}
	s.store.AuditReturn(c.ID, forms.Inspection{Inspector: c.Actor, Damaged: c.Units})
	return "ok"
}
