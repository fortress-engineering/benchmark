// Package indemnity settles claims from immutable findings. The portfolio
// enforces cross-policy uniqueness. Each policy owns its claims and limit.
package indemnity

type portfolio struct {
	Today    int
	Policies map[string]*policy
}

func newPortfolio() *portfolio {
	return &portfolio{Today: 1, Policies: make(map[string]*policy)}
}

func (b *portfolio) advance(day int) string {
	if day <= b.Today {
		return "stale"
	}
	if day > 365_000 {
		return "invalid"
	}
	b.Today = day
	return "ok"
}

func (b *portfolio) quote(id string, terms terms, lookup func(string) (bool, string)) string {
	if b.Policies[id] != nil {
		return "duplicate"
	}
	if !terms.valid() {
		return "invalid"
	}
	active, code := lookup(terms.Unit)
	if code != "ok" {
		return code
	}
	if !active {
		return "conflict"
	}
	b.Policies[id] = &policy{Terms: terms, Status: "quoted", Claims: make(map[string]*claim)}
	return "ok"
}

func (b *portfolio) locate(id string) (*policy, *claim) {
	for _, p := range b.Policies {
		if c := p.Claims[id]; c != nil {
			return p, c
		}
	}
	return nil, nil
}

func (b *portfolio) notified(event string) bool {
	for _, p := range b.Policies {
		for _, c := range p.Claims {
			if c.Event == event {
				return true
			}
		}
	}
	return false
}

func (b *portfolio) notify(id, policyID, event, actor string, read func(string) (finding, string)) string {
	if _, c := b.locate(id); c != nil {
		return "duplicate"
	}
	p := b.Policies[policyID]
	if p == nil {
		return "missing"
	}
	if p.Status != "bound" && p.Status != "expired" {
		return "conflict"
	}
	if b.notified(event) {
		return "duplicate"
	}
	if actor == p.Terms.Underwriter {
		return "separation"
	}
	loss, code := read(event)
	if code != "ok" {
		return code
	}
	return p.acceptNotice(id, policyID, event, actor, loss, b.Today)
}

func (b *portfolio) apply(c *claim, wireID string, read func(string) (remittance, string)) string {
	if c.Status != "authorized" && c.Status != "partial" {
		return "conflict"
	}
	for _, p := range b.Policies {
		for _, other := range p.Claims {
			if _, used := other.Payments[wireID]; used {
				return "duplicate"
			}
		}
	}
	payment, code := read(wireID)
	if code != "ok" {
		return code
	}
	return c.credit(wireID, payment)
}
