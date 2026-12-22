package entity

import "orders/internal/forms"

// A fund reserves against the original charge. Redemption cannot restore allowance.
type Fund struct {
	cases   map[string]forms.Claim
	pledged map[string]int
}

func (f Fund) Records() map[string]forms.Claim { return f.cases }
func (f *Fund) Reserve(sale Sale, managed bool, id, key, actor, label string, points, today, available int) string {
	if sale.Phase != "shipped" && sale.Phase != "returned" {
		return "conflict"
	}
	if !managed {
		return "unrouted"
	}
	if key == "" || actor == "" || points < 1 {
		return "invalid"
	}
	if _, taken := f.cases[key]; taken {
		return "duplicate"
	}
	if label == "" {
		return "denomination"
	}
	if points > sale.Charge-f.pledged[id] {
		return "capacity"
	}
	if available >= 0 && points > available {
		return "budget"
	}
	if f.cases == nil {
		f.cases = make(map[string]forms.Claim)
		f.pledged = make(map[string]int)
	}
	f.cases[key] = forms.Claim{ID: id, Actor: actor, Points: points, Due: today + 7, Status: "open", Currency: label}
	f.pledged[id] += points
	return "ok"
}
func (f Fund) Decide(key, user, role string, today int, approve, audit bool) string {
	t, ok := f.cases[key]
	if !ok {
		return "unknown_case"
	}
	if t.Status != "open" {
		return "conflict"
	}
	required := "service"
	if today > t.Due {
		required = "supervisor"
	}
	if role != required || user == "" || user == t.Actor {
		return "forbidden"
	}
	if approve {
		t.Status = "approved"
		if audit {
			t.Status = "audited"
			t.Reviewer = user
		}
	} else {
		t.Status = "denied"
		f.pledged[t.ID] -= t.Points
	}
	f.cases[key] = t
	return "ok"
}
func (f Fund) Redeem(key, user string) string {
	t, ok := f.cases[key]
	if !ok {
		return "unknown_case"
	}
	if t.Status != "approved" {
		return "conflict"
	}
	if user != t.Actor {
		return "forbidden"
	}
	t.Status = "redeemed"
	f.cases[key] = t
	return "ok"
}
