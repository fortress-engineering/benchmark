package main

import "network/wire"

type interruption struct {
	Kind       string
	Start, End int
}

func (j *productionJob) disruption(id string, today int) wire.Result {
	var tool, safety, power, lost int
	for _, stop := range j.Stops {
		switch stop.Kind {
		case "tool":
			tool++
		case "safety":
			safety++
		case "power":
			power++
		}
		end := stop.End
		if end == 0 {
			end = today
		}
		lost += end - stop.Start
	}
	return row(id, tool, safety, power, lost)
}

func (p *plantState) production(c wire.Command) wire.Result {
	j := p.Jobs[c.ID]
	if j == nil {
		return result("missing")
	}
	s := p.Shifts[j.Shift]
	switch c.Op {
	case "disruption":
		return j.disruption(c.ID, p.Today)
	case "start":
		if j.Status != "planned" {
			return result("conflict")
		}
		if c.Actor != s.Team {
			return result("forbidden")
		}
		if p.Today < s.Day {
			return result("early")
		}
		for _, n := range j.Needs {
			if n.Used != n.Required {
				return result("materials")
			}
		}
		j.Status = "running"
	case "pause":
		if j.Status != "running" {
			return result("conflict")
		}
		if c.Actor != s.Team {
			return result("forbidden")
		}
		if c.Kind != "tool" && c.Kind != "safety" && c.Kind != "power" {
			return result("invalid")
		}
		j.Stops = append(j.Stops, interruption{Kind: c.Kind, Start: p.Today})
		j.Status = "stopped"
	case "resume":
		if j.Status != "stopped" {
			return result("conflict")
		}
		if c.Actor == s.Team {
			return result("forbidden")
		}
		j.Stops[len(j.Stops)-1].End = p.Today
		j.Status = "running"
	case "finish":
		if j.Status != "running" {
			return result("conflict")
		}
		if c.Actor != s.Team {
			return result("forbidden")
		}
		if c.Units < 0 || c.Units > j.Target || c.Amount <= 0 {
			return result("invalid")
		}
		j.FinishDay, j.Yield, j.ActualMinutes = p.Today, c.Units, c.Amount
		j.Status = "testing"
		if j.Yield == 0 {
			j.Status = "waste"
		}
	}
	return result("ok")
}
