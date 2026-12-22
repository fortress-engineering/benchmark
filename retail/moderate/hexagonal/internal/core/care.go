package core

import "orders/internal/forms"

type Care interface {
	Currency(locale, key string) string
	SaveCase(key string, claim forms.Claim)
}

func (s service) resolve(c Command, d State) string {
	if c.Op == "claim" {
		return s.request(c, d)
	}
	x, present := d.Claims[c.Case]
	if !present {
		return "unknown_case"
	}
	switch c.Op {
	case "redeem":
		if x.Status != "approved" {
			return "conflict"
		}
		if c.Actor != x.Actor {
			return "forbidden"
		}
		x.Status = "redeemed"
	default:
		if x.Status != "open" {
			return "conflict"
		}
		if c.Actor == "" || c.Actor == x.Actor || !empowered(c.Role, d.Day, x.Due) {
			return "forbidden"
		}
		x.Status = map[string]string{"deny": "denied", "approve": "approved"}[c.Op]
	}
	if c.Op == "approve" && d.Budgets[d.Routes[x.ID].Country] > 0 {
		x.Status = "audited"
		x.Reviewer = c.Actor
	}
	s.store.SaveCase(c.Case, x)
	return "ok"
}
func empowered(role string, now, due int) bool {
	return role == "service" && now <= due || role == "supervisor" && now > due
}
func (s service) request(c Command, d State) string {
	sale, found := d.Orders[c.ID]
	_, managed := d.Routes[c.ID]
	_, used := d.Claims[c.Case]
	switch {
	case !found:
		return "unknown_order"
	case sale.Status != "shipped" && sale.Status != "returned":
		return "conflict"
	case !managed:
		return "unrouted"
	case c.Points < 1 || len(c.Actor) == 0 || len(c.Case) == 0:
		return "invalid"
	case used:
		return "duplicate"
	}
	label := s.store.Currency(c.Locale, c.Currency)
	if label == "" {
		return "denomination"
	}
	committed := 0
	for _, ticket := range d.Claims {
		if ticket.ID == c.ID && ticket.Status != "denied" {
			committed += ticket.Points
		}
	}
	if c.Points > sale.Total-committed {
		return "capacity"
	}
	region := d.Routes[c.ID].Country
	if ceiling, ok := d.Budgets[region]; ok && !fits(d, region, ceiling, c.Points) {
		return "budget"
	}
	s.store.SaveCase(c.Case, forms.Claim{ID: c.ID, Actor: c.Actor, Points: c.Points, Currency: label, Due: d.Day + 7, Status: "open"})
	return "ok"
}
