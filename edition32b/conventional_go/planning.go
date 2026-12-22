package main

import (
	"strconv"
	"strings"

	"network/wire"
)

type replenishmentPlan struct {
	Site, SKU                   string
	Safety, Target              int
	Free, Recommended, Observed int
}

func (s *supplyState) addPlan(c wire.Command) wire.Result {
	if s.Plans[c.ID] != nil {
		return result("duplicate")
	}
	if c.Units < 0 || c.Amount <= c.Units {
		return result("invalid")
	}
	for _, p := range s.Plans {
		if p.Site == c.Site && p.SKU == c.SKU {
			return result("duplicate")
		}
	}
	s.Plans[c.ID] = &replenishmentPlan{Site: c.Site, SKU: c.SKU, Safety: c.Units, Target: c.Amount}
	return result("ok")
}

func (s *supplyState) handlePlan(c wire.Command, call wire.Call) wire.Result {
	p := s.Plans[c.ID]
	if p == nil {
		return result("missing")
	}
	if c.Op == "forecast" {
		return row(c.ID, p.Site, p.SKU, p.Safety, p.Target, p.Free, p.Recommended, p.Observed)
	}
	reply := contact(call, "warehouse", wire.Command{Op: "stock", Site: p.Site, SKU: p.SKU})
	if reply.Code != "ok" {
		return reply
	}
	fields := strings.Split(reply.Rows[p.SKU], ":")
	if len(fields) != 6 {
		return result("disputed")
	}
	if fields[5] == "frozen" {
		return result("frozen")
	}
	saleable, saleErr := strconv.Atoi(fields[0])
	reserved, reserveErr := strconv.Atoi(fields[1])
	space, capacityErr := strconv.Atoi(fields[4])
	if saleErr != nil || reserveErr != nil || capacityErr != nil || fields[5] != "open" {
		return result("disputed")
	}
	p.Free, p.Recommended, p.Observed = saleable-reserved, 0, s.Today
	if p.Free <= p.Safety {
		p.Recommended = min(p.Target-p.Free, space)
	}
	return result("ok")
}

type tender struct {
	Plan, Actor, Status, WinningQuote string
	Units, Deadline                   int
}

func (s *supplyState) solicit(c wire.Command) wire.Result {
	if s.Tenders[c.ID] != nil {
		return result("duplicate")
	}
	p := s.Plans[c.Ref]
	if p == nil {
		return result("missing")
	}
	if p.Observed != s.Today {
		return result("stale")
	}
	if c.Units <= 0 || c.Units > p.Recommended || c.Day <= s.Today {
		return result("invalid")
	}
	p.Recommended -= c.Units
	s.Tenders[c.ID] = &tender{Plan: c.Ref, Actor: c.Actor, Status: "bidding", Units: c.Units, Deadline: c.Day}
	return result("ok")
}

func (s *supplyState) handleTender(c wire.Command) wire.Result {
	t := s.Tenders[c.ID]
	if t == nil {
		return result("missing")
	}
	if c.Op == "tender" {
		return row(c.ID, t.Plan, t.Units, t.Deadline, t.Actor, t.Status, t.WinningQuote)
	}
	if t.Status != "bidding" {
		return result("conflict")
	}
	if c.Op == "rank" {
		q := s.bestQuote(c.ID)
		if q == nil {
			return result("empty")
		}
		return row(c.ID, q.ID, q.Vendor, q.Gross, q.Tax, q.Arrival)
	}
	if c.Actor != t.Actor {
		return result("forbidden")
	}
	t.Status = "withdrawn"
	p := s.Plans[t.Plan]
	p.Free, p.Recommended, p.Observed = 0, 0, 0
	return result("ok")
}
