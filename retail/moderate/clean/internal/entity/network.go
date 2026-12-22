package entity

import "orders/internal/forms"

type Network struct{ data forms.Network }

func (n Network) View() forms.Network         { return n.data }
func (n Network) Managed(country string) bool { return n.data.Budgets[country] > 0 }
func used(country string, routes map[string]forms.Address, claims map[string]forms.Claim) int {
	total := 0
	for _, c := range claims {
		if c.Status != "denied" && routes[c.ID].Country == country {
			total += c.Points
		}
	}
	return total
}
func (n Network) Allowance(routes map[string]forms.Address, id string, claims map[string]forms.Claim) int {
	market := routes[id].Country
	if !n.Managed(market) {
		return -1
	}
	return n.data.Budgets[market] - used(market, routes, claims)
}
func (n *Network) Ceiling(country string, listed bool, amount int, routes map[string]forms.Address, claims map[string]forms.Claim) string {
	if !listed || amount < 1 || amount > 1_000_000_000 {
		return "invalid"
	}
	if amount < used(country, routes, claims) {
		return "capacity"
	}
	if n.data.Budgets == nil {
		n.data.Budgets = map[string]int{}
	}
	n.data.Budgets[country] = amount
	return "ok"
}
func (f Fund) Countersign(key, user, role string) string {
	ticket, ok := f.cases[key]
	if !ok {
		return "unknown_case"
	}
	if ticket.Status != "audited" {
		return "conflict"
	}
	if role != "payments" || user == "" || ticket.Actor == user || ticket.Reviewer == user {
		return "forbidden"
	}
	ticket.Status = "approved"
	f.cases[key] = ticket
	return "ok"
}
func (n *Network) Interpret(f Fund, key, user, label string) string {
	ticket, ok := f.cases[key]
	if !ok {
		return "unknown_case"
	}
	if ticket.Status != "open" {
		return "conflict"
	}
	if user != ticket.Actor {
		return "forbidden"
	}
	if label == "" {
		return "language"
	}
	if n.data.Languages == nil {
		n.data.Languages = map[string]string{}
	}
	n.data.Languages[key] = label
	return "ok"
}
