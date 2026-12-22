package main

import "network/wire"

func (b *countBook) independent(actor, id string, s *countSheet) bool {
	if actor == s.Planner || actor == s.Analyst {
		return false
	}
	for _, v := range b.Bins {
		if v.Sheet == id && (v.Recorder == actor || v.Checker == actor || v.Resolver == actor) {
			return false
		}
	}
	return true
}

func (b *countBook) review(c wire.Command, s *countSheet) wire.Result {
	l := b.Lines[s.Line]
	switch c.Op {
	case "submit":
		if s.Status != "counting" {
			return result("conflict")
		}
		if s.Planner != c.Actor {
			return result("forbidden")
		}
		x := b.total(c.ID)
		if x.bins == 0 {
			return result("empty")
		}
		if x.remaining != 0 {
			return result("pending")
		}
		if x.quantity > 1000000 {
			return result("invalid")
		}
		if x.quantity < s.Reserved {
			return result("shortage")
		}
		p := b.Policies[l.Policy]
		s.Actual, s.Delta = x.quantity, x.quantity-s.Before
		s.Value = s.Delta * p.Cost
		deviation := max(-s.Delta, s.Delta)
		s.Within = deviation <= p.Tolerance && deviation*10000 <= s.Before*p.Basis
		s.Status = "exceptional"
		if s.Within {
			s.Status = "submitted"
		}
	case "investigate":
		if s.Status != "exceptional" {
			return result("conflict")
		}
		if !b.independent(c.Actor, c.ID, s) {
			return result("forbidden")
		}
		if c.Kind != "loss" && c.Kind != "surplus" && c.Kind != "mispick" {
			return result("invalid")
		}
		if c.Kind == "loss" && s.Delta >= 0 || c.Kind == "surplus" && s.Delta <= 0 {
			return result("mismatch")
		}
		s.Cause, s.Analyst, s.Status = c.Kind, c.Actor, "submitted"
	case "approve":
		if s.Status != "submitted" {
			return result("conflict")
		}
		if !b.independent(c.Actor, c.ID, s) {
			return result("forbidden")
		}
		s.Supervisor, s.Status = c.Actor, "approved"
	case "abandon":
		switch s.Status {
		case "counting", "submitted", "exceptional", "obsolete":
		default:
			return result("conflict")
		}
		if s.Planner != c.Actor {
			return result("forbidden")
		}
		s.Status, l.Open = "abandoned", ""
	}
	return result("ok")
}
