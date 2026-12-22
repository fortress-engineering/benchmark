package care

import "orders/internal/forms"

type Ticket struct{ award forms.Claim }
type Register struct{ tickets map[string]*Ticket }

func New() *Register { return &Register{map[string]*Ticket{}} }
func (r *Register) Report() map[string]forms.Claim {
	result := map[string]forms.Claim{}
	for k, t := range r.tickets {
		result[k] = t.award
	}
	return result
}
func (r *Register) File(key, id, actor, name string, day, points, ceiling int) string {
	if actor == "" || key == "" || points < 1 {
		return "invalid"
	}
	if r.tickets[key] != nil {
		return "duplicate"
	}
	if name == "" {
		return "denomination"
	}
	for _, other := range r.tickets {
		if other.award.ID == id && other.award.Status != "denied" {
			ceiling -= other.award.Points
		}
	}
	if points > ceiling {
		return "capacity"
	}
	r.tickets[key] = &Ticket{forms.Claim{ID: id, Actor: actor, Currency: name, Due: day + 7, Points: points, Status: "open"}}
	return "ok"
}
func (r *Register) Find(key string) *Ticket { return r.tickets[key] }
func (t *Ticket) Redeem(actor string) string {
	if t.award.Status != "approved" {
		return "conflict"
	}
	if t.award.Actor != actor {
		return "forbidden"
	}
	t.award.Status = "redeemed"
	return "ok"
}
func (t *Ticket) Assess(actor, role string, day int, approve bool) string {
	a := &t.award
	if a.Status != "open" {
		return "conflict"
	}
	if actor == "" || a.Actor == actor {
		return "forbidden"
	}
	if day <= a.Due && role != "service" || day > a.Due && role != "supervisor" {
		return "forbidden"
	}
	if approve {
		a.Status = "approved"
	} else {
		a.Status = "denied"
	}
	return "ok"
}
