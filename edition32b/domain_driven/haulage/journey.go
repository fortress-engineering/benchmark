package haulage

import "network/decision"

type Journey struct {
	Assignment
	Leg
	Due, Departed, Arrived int
	Receiver, Status       string
	Manifest               map[string]*Cargo
	Log                    map[string]Sample
}

func (j *Journey) Weight() int {
	kg := 0
	for _, c := range j.Manifest {
		if c.Status != "cancelled" {
			kg += c.Weight()
		}
	}
	return kg
}

func (b Board) Depart(id, actor string, today int, blocked bool) decision.Code {
	j := b.Trips[id]
	if j == nil {
		return decision.Missing
	}
	if j.Status != "planned" {
		return decision.Conflict
	}
	if actor != j.Driver {
		return decision.Forbidden
	}
	if today < j.Planned {
		return "early"
	}
	if blocked {
		return "blocked"
	}
	if b.Vehicles[j.Truck].Grounded {
		return "grounded"
	}
	for _, other := range b.Trips {
		if other.Status == "moving" && (j.Truck == other.Truck || j.Driver == other.Driver) {
			return "busy"
		}
	}
	if j.Weight() == 0 {
		return "empty"
	}
	for _, c := range j.Manifest {
		if c.Status != "cancelled" && c.Status != "loaded" {
			return decision.Waiting
		}
	}
	j.Departed, j.Status = today, "moving"
	return decision.OK
}

func (j *Journey) Arrive(actor string, today int) decision.Code {
	if j == nil {
		return decision.Missing
	}
	if j.Status != "moving" {
		return decision.Conflict
	}
	if actor == j.Driver {
		return decision.Forbidden
	}
	if today < j.Departed+j.Days {
		return "early"
	}
	if j.requiresMonitoring() && j.Climate().DaysSampled != today-j.Departed+1 {
		return "gap"
	}
	j.Arrived, j.Receiver, j.Status = today, actor, "arrived"
	for _, c := range j.Manifest {
		if c.Status == "loaded" {
			c.Status = "awaiting"
		}
	}
	return decision.OK
}

func (j *Journey) Finish() decision.Code {
	if j == nil {
		return decision.Missing
	}
	if j.Status != "arrived" {
		return decision.Conflict
	}
	for _, c := range j.Manifest {
		switch c.Status {
		case "cancelled", "lost", "stocked":
		default:
			return decision.Waiting
		}
	}
	j.Status = "complete"
	return decision.OK
}
