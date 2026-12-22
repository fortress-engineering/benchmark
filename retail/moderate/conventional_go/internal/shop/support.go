package shop

import (
	"orders/internal/forms"
	"orders/internal/tables"
)

func (s *Store) service(c Command) string {
	if c.Op == "claim" {
		return s.openCase(c)
	}
	ticket, ok := s.Claims[c.Case]
	if !ok {
		return "unknown_case"
	}
	if c.Op == "redeem" {
		if ticket.Status != "approved" {
			return "conflict"
		}
		if ticket.Actor != c.Actor {
			return "forbidden"
		}
		ticket.Status = "redeemed"
	} else {
		if ticket.Status != "open" {
			return "conflict"
		}
		role := "service"
		if s.Day > ticket.Due {
			role = "supervisor"
		}
		if c.Role != role || c.Actor == "" || c.Actor == ticket.Actor {
			return "forbidden"
		}
		ticket.Status = "denied"
		if c.Op == "approve" {
			ticket.Status = "approved"
			if s.Budgets[s.Routes[ticket.ID].Country] > 0 {
				ticket.Status = "audited"
				ticket.Reviewer = c.Actor
			}
		}
	}
	s.Claims[c.Case] = ticket
	return "ok"
}
func (s *Store) openCase(c Command) string {
	sale, ok := s.Orders[c.ID]
	if !ok {
		return "unknown_order"
	}
	if sale.Status != "shipped" && sale.Status != "returned" {
		return "conflict"
	}
	if _, ok := s.Routes[c.ID]; !ok {
		return "unrouted"
	}
	if c.Case == "" || c.Actor == "" || c.Points <= 0 {
		return "invalid"
	}
	if _, ok := s.Claims[c.Case]; ok {
		return "duplicate"
	}
	name := tables.Directory{}.Currency(c.Locale, c.Currency)
	if name == "" {
		return "denomination"
	}
	available := sale.Total
	for _, x := range s.Claims {
		if x.ID == c.ID && x.Status != "denied" {
			available -= x.Points
		}
	}
	if c.Points > available {
		return "capacity"
	}
	country := s.Routes[c.ID].Country
	if limit, ok := s.Budgets[country]; ok && c.Points > limit-s.spent(country) {
		return "budget"
	}
	if s.Claims == nil {
		s.Claims = map[string]forms.Claim{}
	}
	s.Claims[c.Case] = forms.Claim{ID: c.ID, Actor: c.Actor, Currency: name, Points: c.Points, Due: s.Day + 7, Status: "open"}
	return "ok"
}
