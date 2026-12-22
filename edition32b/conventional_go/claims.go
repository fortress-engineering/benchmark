package main

import "network/wire"

type repairClaim struct {
	Ticket, Filer, Assessor, Status string
	Approved                        int
}

func (s *serviceState) fileClaim(c wire.Command) wire.Result {
	if s.Claims[c.ID] != nil {
		return result("duplicate")
	}
	t := s.Tickets[c.Ref]
	if t == nil {
		return result("missing")
	}
	if t.Status != "closed" {
		return result("conflict")
	}
	if t.Agreed.Benefit == 0 {
		return result("excluded")
	}
	if t.Claim != "" {
		return result("duplicate")
	}
	if s.Today > t.ClosedDay+30 {
		return result("late")
	}
	if c.Actor == t.Technician || c.Actor == s.Shifts[t.Visit].Technician {
		return result("forbidden")
	}
	s.Claims[c.ID] = &repairClaim{Ticket: c.Ref, Filer: c.Actor, Status: "filed"}
	t.Claim = c.ID
	return result("ok")
}

func (s *serviceState) handleClaim(c wire.Command) wire.Result {
	claim := s.Claims[c.ID]
	if claim == nil {
		return result("missing")
	}
	benefit := s.Tickets[claim.Ticket].Agreed.Benefit
	switch c.Op {
	case "claim":
		return row(c.ID, claim.Ticket, benefit, claim.Approved, claim.Status, claim.Filer, claim.Assessor)
	case "assess":
		if claim.Status != "filed" {
			return result("conflict")
		}
		if claim.Filer == c.Actor {
			return result("forbidden")
		}
		if c.Amount < 0 || c.Amount > benefit {
			return result("invalid")
		}
		claim.Approved, claim.Assessor = c.Amount, c.Actor
		claim.Status = "challenged"
		if c.Amount == benefit {
			claim.Status = "settled"
		}
	case "appeal", "accept":
		if claim.Status != "challenged" {
			return result("conflict")
		}
		if claim.Filer != c.Actor {
			return result("forbidden")
		}
		if c.Op == "appeal" {
			claim.Status = "appealed"
		} else {
			claim.Status = "settled"
		}
	case "decide":
		if claim.Status != "appealed" {
			return result("conflict")
		}
		if c.Actor == claim.Filer || c.Actor == claim.Assessor {
			return result("forbidden")
		}
		if c.Amount < claim.Approved || c.Amount > benefit {
			return result("invalid")
		}
		claim.Approved, claim.Status = c.Amount, "settled"
	}
	return result("ok")
}
