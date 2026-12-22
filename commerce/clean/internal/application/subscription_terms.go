package application

import "network/internal/domain"

func (s *Subscriptions) catalog(c Command) domain.Fault {
	p := s.Plans[c.ID]
	if c.Op == "plan" {
		if p != nil {
			return duplicate
		}
		p = &domain.MeteredPlan{SKU: c.SKU, Status: "active", Duration: c.Day, Flat: c.Amount, Included: c.Units, BasisPoints: c.Tax}
		if !p.Valid() {
			return domain.Invalid
		}
		s.Plans[c.ID] = p
		return ""
	}
	if c.Op == "band" {
		if _, exists := s.BandPlans[c.ID]; exists {
			return duplicate
		}
		p = s.Plans[c.Ref]
	}
	if p == nil {
		return missing
	}
	switch c.Op {
	case "band":
		if f := p.AddBand(c.Units, c.Amount); f != "" {
			return f
		}
		s.BandPlans[c.ID] = c.Ref
	case "seal":
		return p.Seal()
	case "withdraw":
		if p.Status != "sealed" {
			return domain.Conflict
		}
		p.Status = "retired"
	}
	return ""
}

func (s *Subscriptions) apply(c SubscriptionCommand, registry DeviceRegistry) domain.Fault {
	if s.Contracts[c.ID] != nil {
		return duplicate
	}
	plan := s.Plans[c.Key]
	if plan == nil {
		return missing
	}
	if plan.Status != "sealed" {
		return domain.Conflict
	}
	order, owner, active, f := registry.Device(c.Ref)
	if f != "" {
		return f
	}
	if owner != c.Actor {
		return domain.Forbidden
	}
	if !active {
		return "inactive"
	}
	for _, sub := range s.Contracts {
		if sub.Device == c.Ref && (sub.Status == "pending" || sub.Status == "active" || sub.Status == "paused") {
			return duplicate
		}
	}
	s.Contracts[c.ID] = &domain.Subscription{Device: c.Ref, Order: order, Owner: owner, Status: "pending", BillingCycle: domain.BillingCycle{Plan: c.Key}}
	return ""
}

func (s *Subscriptions) lifecycle(c Command, p SubscriptionProviders) domain.Fault {
	sub := s.Contracts[c.ID]
	if sub == nil {
		return missing
	}
	switch c.Op {
	case "activate":
		if sub.Status != "pending" {
			return domain.Conflict
		}
		sku, remaining, f := p.Entitlement(sub.Order)
		if f != "" {
			return f
		}
		plan := s.Plans[sub.Plan]
		if sku != plan.SKU {
			return "mismatch"
		}
		if remaining <= 0 {
			return "ineligible"
		}
		return sub.StartCycle(sub.Plan, s.Today, plan.Duration)
	case "renew":
		if sub.Status != "paused" || sub.Stop {
			return domain.Conflict
		}
		if s.Invoices[sub.Invoice].Status != "settled" {
			return "balance"
		}
		_, owner, active, f := p.Device(sub.Device)
		if f != "" {
			return f
		}
		if !active || owner != sub.Owner {
			return "ineligible"
		}
		plan := sub.Plan
		if sub.Next != "" {
			plan = sub.Next
		}
		return sub.StartCycle(plan, s.Today, s.Plans[plan].Duration)
	case "cancel":
		if sub.Status != "pending" {
			return domain.Conflict
		}
		if c.Actor != sub.Owner {
			return domain.Forbidden
		}
		sub.Status = "cancelled"
	case "change":
		if sub.Status != "active" {
			return domain.Conflict
		}
		if c.Actor != sub.Owner {
			return domain.Forbidden
		}
		next := s.Plans[c.Ref]
		if next == nil {
			return missing
		}
		if next.Status != "sealed" {
			return domain.Conflict
		}
		if c.Ref == sub.Plan || next.SKU != s.Plans[sub.Plan].SKU {
			return "mismatch"
		}
		sub.Next = c.Ref
	case "stop":
		if sub.Status != "active" && sub.Status != "paused" {
			return domain.Conflict
		}
		if c.Actor != sub.Owner {
			return domain.Forbidden
		}
		sub.Stop = true
	case "terminate":
		if sub.Status != "paused" || !sub.Stop {
			return domain.Conflict
		}
		sub.Status = "ended"
	}
	return ""
}
