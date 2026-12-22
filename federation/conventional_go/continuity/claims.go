package continuity

import (
	"fmt"
	"strconv"

	"network/wire"
)

type claim struct {
	Policy, Event, Claimant, Status string
	Finding                         finding
	Reserved, Paid                  int
	Assessments                     []assessment
	Payments                        map[string]int
}

type finding struct {
	Asset, Unit                        string
	Opened, Closed, Excess, Cost, Loss int
}

type assessment struct {
	Adjuster                           string
	Allowed, CalculatedShare, Reserved int
}

func (s *insurance) notify(c wire.Command, call wire.Call) wire.Result {
	if s.Claims[c.ID] != nil {
		return result("duplicate")
	}
	p := s.Policies[c.Ref]
	if p == nil {
		return result("missing")
	}
	if p.Status != "bound" && p.Status != "expired" {
		return result("conflict")
	}
	for _, q := range s.Claims {
		if q.Event == c.Key {
			return result("duplicate")
		}
	}
	if c.Actor == p.Underwriter {
		return result("separation")
	}
	f, r := projection(call, "outage", "finding", c.Key, 7)
	if r.Code != "ok" {
		return r
	}
	if f[1] != p.Unit {
		return result("mismatch")
	}
	event := finding{Asset: f[0], Unit: f[1], Opened: number(f[2]), Closed: number(f[3]), Excess: number(f[4]), Cost: number(f[5]), Loss: number(f[6])}
	start, end := (event.Opened-1)/24+1, (event.Closed-1)/24+1
	if start < p.Start || start > p.End {
		return result("uncovered")
	}
	if end > s.Today {
		return result("early")
	}
	if end < s.Today-30 {
		return result("late")
	}
	s.Claims[c.ID] = &claim{Policy: c.Ref, Event: c.Key, Claimant: c.Actor, Status: "notified", Finding: event, Payments: make(map[string]int)}
	return result("ok")
}

func (q *claim) adjuster() string {
	if len(q.Assessments) == 0 {
		return ""
	}
	return q.Assessments[len(q.Assessments)-1].Adjuster
}

func (q *claim) independent(actor string, p *policy) bool {
	return actor != q.Claimant && actor != p.Underwriter && actor != q.adjuster()
}

func (s *insurance) handleClaim(c wire.Command, call wire.Call) wire.Result {
	q := s.Claims[c.ID]
	if q == nil {
		return result("missing")
	}
	p := s.Policies[q.Policy]
	switch c.Op {
	case "claim":
		return row(c.ID, fmt.Sprintf("%s:%s:%s:%s:%s:%d:%d:%d", q.Policy, q.Event, q.Claimant, q.Status, identifier(q.adjuster()), q.Reserved, q.Paid, len(q.Assessments)))
	case "history":
		out := make(map[string]string)
		for i, a := range q.Assessments {
			out[strconv.Itoa(i+1)] = fmt.Sprintf("%s:%d:%d:%d", a.Adjuster, a.Allowed, a.CalculatedShare, a.Reserved)
		}
		return rows(out)
	case "loss":
		f := q.Finding
		return row(c.ID, fmt.Sprintf("%s:%d:%d:%d:%d", f.Asset, f.Opened, f.Closed, f.Cost, f.Loss))
	case "adjust":
		if q.Status != "notified" && q.Status != "reopened" {
			return result("conflict")
		}
		if c.Actor == q.Claimant || c.Actor == p.Underwriter {
			return result("separation")
		}
		if c.Amount < 0 || c.Amount > min(1_000_000, q.Finding.Loss) {
			return result("invalid")
		}
		base := max(0, c.Amount+q.Finding.Cost-p.Deductible)
		share := (base*p.Share + 5_000) / 10_000
		q.Reserved = min(s.totals(q.Policy).available, share)
		q.Assessments = append(q.Assessments, assessment{Adjuster: c.Actor, Allowed: c.Amount, CalculatedShare: share, Reserved: q.Reserved})
		q.Status = "assessed"
	case "respond":
		if q.Status != "assessed" {
			return result("conflict")
		}
		if c.Actor != q.Claimant {
			return result("denied")
		}
		switch c.Kind {
		case "agree":
			q.Status = "agreed"
		case "object":
			q.Status = "disputed"
		default:
			return result("invalid")
		}
	case "arbitrate":
		if q.Status != "disputed" {
			return result("conflict")
		}
		if !q.independent(c.Actor, p) {
			return result("separation")
		}
		switch c.Kind {
		case "uphold":
			q.Status = "agreed"
		case "revise":
			q.Status, q.Reserved = "reopened", 0
		case "deny":
			q.Status, q.Reserved = "denied", 0
		default:
			return result("invalid")
		}
	case "withdraw":
		if q.Status != "notified" && q.Status != "assessed" && q.Status != "reopened" {
			return result("conflict")
		}
		if c.Actor != q.Claimant {
			return result("denied")
		}
		q.Status, q.Reserved = "withdrawn", 0
	case "authorize":
		if q.Status != "agreed" {
			return result("conflict")
		}
		if !q.independent(c.Actor, p) {
			return result("separation")
		}
		if q.Reserved == 0 {
			return result("empty")
		}
		r := contact(call, "charter", wire.Command{Op: "sign", ID: "p/" + c.ID, Ref: c.Ref, Actor: c.Actor, Site: p.Unit, Key: "cover", Kind: "receive", Amount: q.Reserved})
		if r.Code != "ok" {
			return r
		}
		q.Status = "authorized"
	case "clear":
		if q.Status != "agreed" || q.Reserved != 0 {
			return result("conflict")
		}
		q.Status = "settled"
	case "apply":
		return s.apply(q, c.Ref, call)
	case "payments":
		out := make(map[string]string)
		for id, amount := range q.Payments {
			out[id] = strconv.Itoa(amount)
		}
		return rows(out)
	}
	return result("ok")
}

func (s *insurance) apply(q *claim, id string, call wire.Call) wire.Result {
	if q.Status != "authorized" && q.Status != "partial" {
		return result("conflict")
	}
	for _, other := range s.Claims {
		if _, used := other.Payments[id]; used {
			return result("duplicate")
		}
	}
	transfer, r := projection(call, "treasury", "wire", id, 8)
	if r.Code != "ok" {
		return r
	}
	if transfer[7] != "final" {
		return result("waiting")
	}
	amount := number(transfer[1])
	if amount > q.Reserved {
		return result("excess")
	}
	q.Payments[id] = amount
	q.Reserved -= amount
	q.Paid += amount
	q.Status = "partial"
	if q.Reserved == 0 {
		q.Status = "settled"
	}
	return result("ok")
}
