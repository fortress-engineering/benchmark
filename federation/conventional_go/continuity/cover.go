package continuity

import (
	"encoding/json"
	"fmt"

	"network/wire"
)

type insurance struct {
	Today    int
	Policies map[string]*policy
	Claims   map[string]*claim
}

type policy struct {
	Unit, Underwriter, Status            string
	Limit, Share, Deductible, Start, End int
}

// Cover handles one command on the policy calendar, independent of the field clock.
func Cover(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var s insurance
	if previous == nil {
		s = insurance{Today: 1, Policies: make(map[string]*policy), Claims: make(map[string]*claim)}
	} else if err := json.Unmarshal(previous, &s); err != nil || s.Today < 1 || s.Policies == nil || s.Claims == nil {
		panic("invalid cover snapshot")
	}
	return finish(previous, &s, s.execute(c, call))
}

func (s *insurance) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today {
			return result("stale")
		}
		if c.Day > 365_000 {
			return result("invalid")
		}
		s.Today = c.Day
		return result("ok")
	case "quote":
		return s.quote(c, call)
	case "bind", "lapse", "policy", "exposure", "close", "statement":
		return s.handlePolicy(c, call)
	case "notify":
		return s.notify(c, call)
	case "adjust", "respond", "arbitrate", "withdraw", "claim", "history", "loss", "authorize", "clear", "apply", "payments":
		return s.handleClaim(c, call)
	default:
		return result("unknown")
	}
}

func (s *insurance) quote(c wire.Command, call wire.Call) wire.Result {
	if s.Policies[c.ID] != nil {
		return result("duplicate")
	}
	if c.Amount < 1 || c.Amount > 1_000_000 || c.Tax < 1 || c.Tax > 10_000 || c.Units < 0 || c.Units >= c.Amount {
		return result("invalid")
	}
	unit, r := projection(call, "charter", "unit", c.Site, 4)
	if r.Code != "ok" {
		return r
	}
	if unit[3] != "active" {
		return result("conflict")
	}
	s.Policies[c.ID] = &policy{Unit: c.Site, Underwriter: c.Actor, Status: "quoted", Limit: c.Amount, Share: c.Tax, Deductible: c.Units}
	return result("ok")
}

func (s *insurance) handlePolicy(c wire.Command, call wire.Call) wire.Result {
	p := s.Policies[c.ID]
	if p == nil {
		return result("missing")
	}
	switch c.Op {
	case "policy":
		return row(c.ID, fmt.Sprintf("%s:%s:%d:%d:%d:%s:%d:%d", p.Unit, p.Underwriter, p.Limit, p.Share, p.Deductible, p.Status, p.Start, p.End))
	case "exposure":
		t := s.totals(c.ID)
		return row(c.ID, fmt.Sprintf("%d:%d:%d", t.reserved, t.paid, t.available))
	case "bind":
		if p.Status != "quoted" {
			return result("conflict")
		}
		if p.Underwriter == c.Actor {
			return result("separation")
		}
		if c.Day < s.Today || c.Day > 365_000 {
			return result("invalid")
		}
		r := contact(call, "charter", wire.Command{Op: "sign", ID: c.ID, Ref: c.Ref, Actor: c.Actor, Site: p.Unit, Key: "cover", Kind: "procure", Amount: p.Limit})
		if r.Code != "ok" {
			return r
		}
		p.Status, p.Start, p.End = "bound", s.Today, c.Day
	case "lapse":
		if p.Status != "bound" {
			return result("conflict")
		}
		if s.Today <= p.End {
			return result("early")
		}
		p.Status = "expired"
	case "close":
		if p.Status != "expired" {
			return result("conflict")
		}
		if s.Today <= p.End+30 {
			return result("early")
		}
		if s.totals(c.ID).pending > 0 {
			return result("pending")
		}
		p.Status = "closed"
	case "statement":
		if p.Status != "closed" {
			return result("conflict")
		}
		t := s.totals(c.ID)
		return row(c.ID, fmt.Sprintf("%d:%d:%d:%d:%d", t.count, t.denied, t.paid, t.available, t.loss))
	}
	return result("ok")
}

type policyTotals struct {
	count, denied, pending          int
	reserved, paid, available, loss int
}

// The live claim balances are the source of truth for available cover.
// Historical reserves remain in assessment history even after release.
func (s *insurance) totals(id string) policyTotals {
	var t policyTotals
	for _, q := range s.Claims {
		if q.Policy != id {
			continue
		}
		t.count++
		t.loss += q.Finding.Cost + q.Finding.Loss
		t.reserved += q.Reserved
		t.paid += q.Paid
		switch q.Status {
		case "denied":
			t.denied++
		case "settled", "withdrawn":
		default:
			t.pending++
		}
	}
	t.available = s.Policies[id].Limit - t.reserved - t.paid
	return t
}
