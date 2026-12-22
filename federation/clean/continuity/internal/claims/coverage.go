// Package claims coordinates the policy and claims register with its peers.
package claims

import "network/group/continuity/internal/insurance"

type Mandate struct {
	Request, Actor, Reference, Unit, Role string
	Amount                                int64
}

type Remittance struct {
	Final     bool
	Principal int64
}

type Counterparties interface {
	ActiveUnit(id string) (bool, string)
	Sign(Mandate) string
	Finding(id string) (insurance.Finding, string)
	Wire(id string) (Remittance, string)
}

type Service struct {
	*insurance.Portfolio
	Peers Counterparties
}

func (s Service) Quote(id string, terms insurance.Terms) string {
	if s.Policies[id] != nil {
		return "duplicate"
	}
	if !terms.Valid() {
		return "invalid"
	}
	active, code := s.Peers.ActiveUnit(terms.Unit)
	if code != "" {
		return code
	}
	if !active {
		return "conflict"
	}
	s.Policies[id] = &insurance.Policy{Terms: terms, Status: "quoted"}
	return ""
}

func (s Service) Bind(id, actor, ref string, end int64) string {
	p := s.Policies[id]
	if p == nil {
		return "missing"
	}
	if code := p.CanBind(actor, s.Today, end); code != "" {
		return code
	}
	request := Mandate{Request: id, Actor: actor, Reference: ref, Unit: p.Unit, Role: "procure", Amount: p.Limit}
	if code := s.Peers.Sign(request); code != "" {
		return code
	}
	p.Start, p.End, p.Status = s.Today, end, "bound"
	return ""
}

func (s Service) Lapse(id string) string {
	p := s.Policies[id]
	if p == nil {
		return "missing"
	}
	return p.Lapse(s.Today)
}

func (s Service) Notify(id, policy, event, actor string) string {
	if s.Claims[id] != nil {
		return "duplicate"
	}
	p := s.Policies[policy]
	if p == nil {
		return "missing"
	}
	if p.Status != "bound" && p.Status != "expired" {
		return "conflict"
	}
	for _, c := range s.Claims {
		if c.Event == event {
			return "duplicate"
		}
	}
	if p.Underwriter == actor {
		return "separation"
	}
	finding, code := s.Peers.Finding(event)
	if code != "" {
		return code
	}
	if code = finding.Covered(p, s.Today); code != "" {
		return code
	}
	s.Claims[id] = &insurance.Claim{Policy: policy, Event: event, Claimant: actor, Finding: finding, Status: "notified", Payments: map[string]int64{}}
	return ""
}

func (s Service) Respond(id, actor, decision string) string {
	c := s.Claims[id]
	if c == nil {
		return "missing"
	}
	return c.Respond(actor, decision)
}

func (s Service) Arbitrate(id, actor, decision string) string {
	c := s.Claims[id]
	if c == nil {
		return "missing"
	}
	return c.Arbitrate(actor, s.Policies[c.Policy].Underwriter, decision)
}

func (s Service) Withdraw(id, actor string) string {
	c := s.Claims[id]
	if c == nil {
		return "missing"
	}
	return c.Withdraw(actor)
}

func (s Service) Clear(id string) string {
	c := s.Claims[id]
	if c == nil {
		return "missing"
	}
	return c.Clear()
}

func (s Service) Authorize(id, actor, ref string) string {
	c := s.Claims[id]
	if c == nil {
		return "missing"
	}
	p := s.Policies[c.Policy]
	if code := c.CanAuthorize(actor, p.Underwriter); code != "" {
		return code
	}
	request := Mandate{Request: "p/" + id, Actor: actor, Reference: ref, Unit: p.Unit, Role: "receive", Amount: c.Reserved}
	if code := s.Peers.Sign(request); code != "" {
		return code
	}
	c.Status = "authorized"
	return ""
}

func (s Service) Apply(id, ref string) string {
	c := s.Claims[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "authorized" && c.Status != "partial" {
		return "conflict"
	}
	for _, other := range s.Claims {
		if _, ok := other.Payments[ref]; ok {
			return "duplicate"
		}
	}
	transfer, code := s.Peers.Wire(ref)
	if code != "" {
		return code
	}
	if !transfer.Final {
		return "waiting"
	}
	return c.Apply(ref, transfer.Principal)
}
