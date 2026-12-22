package shop

import (
	"orders/internal/trade"
	"sort"
)

func (s *Store) plan(w trade.Input) string {
	if !s.allowed(w.Actor, w.From, "planner") {
		return "forbidden"
	}
	if s.Depots[w.From].Paused {
		return "conflict"
	}
	if w.Key == "" {
		return "invalid"
	}
	if _, ok := s.Jobs[w.Key]; ok {
		return "duplicate"
	}
	if _, ok := s.Products[w.SKU]; !ok {
		return "missing"
	}
	if w.Units < 1 || w.Units > 10000 || w.Day < s.Day || w.Day > 365000 {
		return "invalid"
	}
	var materials []trade.Part
	for _, p := range s.Parts {
		if p.SKU == w.SKU {
			materials = append(materials, p)
		}
	}
	if len(materials) == 0 {
		return "incomplete"
	}
	sort.Slice(materials, func(i, j int) bool { return materials[i].Material < materials[j].Material })
	var lines []trade.Line
	for _, p := range materials {
		portion := s.selectBins(w.From, p.Material, w.Units*p.Units)
		if portion == nil {
			return "capacity"
		}
		lines = append(lines, portion...)
	}
	s.holdLines(lines, 1, 0)
	if s.Jobs == nil {
		s.Jobs = map[string]trade.Job{}
	}
	s.Jobs[w.Key] = trade.Job{Site: w.From, SKU: w.SKU, Planner: w.Actor, Units: w.Units, Due: w.Day, Lines: lines, Status: "scheduled"}
	return "ok"
}

func (s *Store) job(op string, w trade.Input) string {
	j, ok := s.Jobs[w.Key]
	if !ok {
		return "missing"
	}
	if op == "abortjob" {
		if !s.allowed(w.Actor, j.Site, "planner") {
			return "forbidden"
		}
		if j.Status != "scheduled" && j.Status != "running" {
			return "conflict"
		}
		s.holdLines(j.Lines, -1, 0)
		j.Status = "aborted"
	} else {
		if !s.allowed(w.Actor, j.Site, "foreman") {
			return "forbidden"
		}
		if op == "startjob" {
			if j.Status != "scheduled" {
				return "conflict"
			}
			if j.Planner == w.Actor {
				return "forbidden"
			}
			if j.Due > s.Day {
				return "early"
			}
			if _, ok := s.lineValue(j.Lines); !ok {
				return "blocked"
			}
			j.Operator, j.Status = w.Actor, "running"
		} else {
			if j.Status != "running" {
				return "conflict"
			}
			if w.Actor != j.Operator {
				return "forbidden"
			}
			if w.Ref == "" {
				return "invalid"
			}
			if _, ok := s.Bins[w.Ref]; ok {
				return "duplicate"
			}
			cost, ok := s.lineValue(j.Lines)
			if !ok {
				return "blocked"
			}
			if w.Amount < 0 || w.Amount > 1_000_000 || w.Day <= s.Day {
				return "invalid"
			}
			for _, line := range j.Lines {
				if s.Bins[line.Bin].Expires < w.Day {
					return "invalid"
				}
			}
			unit := (cost + w.Amount + j.Units - 1) / j.Units
			if unit > 1_000_000 {
				return "capacity"
			}
			s.holdLines(j.Lines, -1, -1)
			s.putBin(w.Ref, trade.Bin{Site: j.Site, SKU: j.SKU, Batch: w.Key, OnHand: j.Units, Cost: unit, Expires: w.Day})
			j.Output, j.Value, j.Status = w.Ref, cost+w.Amount, "finished"
		}
	}
	s.Jobs[w.Key] = j
	return "ok"
}
