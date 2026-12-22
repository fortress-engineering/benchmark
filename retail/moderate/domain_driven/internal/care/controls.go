package care

func (r *Register) Used(market string) int {
	sum := 0
	for _, t := range r.tickets {
		if t.market == market && t.award.Status != "denied" {
			sum += t.award.Points
		}
	}
	return sum
}
func (r *Register) Governed(t *Ticket) bool { return r.limits[t.market] > 0 }
func (r *Register) SetLimit(market string, n int) string {
	if n <= 0 || n > 1000000000 {
		return "invalid"
	}
	if r.Used(market) > n {
		return "capacity"
	}
	r.limits[market] = n
	return "ok"
}
func (r *Register) Budgets() map[string]int {
	out := map[string]int{}
	for k, n := range r.limits {
		out[k] = n
	}
	return out
}
func (r *Register) Interpreters() map[string]string {
	out := map[string]string{}
	for k, t := range r.tickets {
		if t.language != "" {
			out[k] = t.language
		}
	}
	return out
}
func (t *Ticket) Translate(actor, language string) string {
	if t.award.Status != "open" {
		return "conflict"
	}
	if t.award.Actor != actor {
		return "forbidden"
	}
	if language == "" {
		return "language"
	}
	t.language = language
	return "ok"
}
func (t *Ticket) Sign(actor, role string) string {
	a := &t.award
	if a.Status != "audited" {
		return "conflict"
	}
	if actor == "" || role != "payments" || a.Actor == actor || a.Reviewer == actor {
		return "forbidden"
	}
	a.Status = "approved"
	return "ok"
}
