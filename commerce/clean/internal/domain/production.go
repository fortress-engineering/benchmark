package domain

const LastProductionDay = 365000

type Roster struct {
	Site, Team               string
	Day, Minutes, Free, Rate int
}

type Job struct {
	Recipe, Shift, Planner, Status      string
	Target, Due                         int
	Requirements                        map[string]*Requirement
	ReservedMinutes, Rate, MaterialCost int
	ActualMinutes, Yield, FinishDay     int
	Stops                               Disruption
	Inspection                          Inspection
	Entry                               string
}

func (r *Roster) Schedule(today int, recipe Recipe, j *Job) Fault {
	if r.Day < today {
		return "late"
	}
	if j.Due < r.Day || j.Due > LastProductionDay {
		return Invalid
	}
	lines, f := recipe.Standard(j.Target)
	if f != "" {
		return f
	}
	minutes := recipe.Minutes * j.Target
	if minutes > r.Free {
		return "capacity"
	}
	r.Free -= minutes
	j.ReservedMinutes, j.Rate = minutes, r.Rate
	j.Requirements, j.Status = lines, "planned"
	return ""
}

func (j *Job) Cancel(actor string, r *Roster) Fault {
	if j.Status != "planned" {
		return Conflict
	}
	for _, req := range j.Requirements {
		if req.Drawn != 0 {
			return Conflict
		}
	}
	if actor != j.Planner {
		return Forbidden
	}
	r.Free += j.ReservedMinutes
	j.Status = "cancelled"
	return ""
}

type Slip struct {
	Job, Ingredient, Lot, Status string
	Units, Price                 int
}

func (j *Job) Issue(s *Slip) Fault {
	if j.Status != "planned" {
		return Conflict
	}
	line := j.Requirements[s.Ingredient]
	if line == nil {
		return "missing"
	}
	if s.Units <= 0 || s.Price < 1 || s.Price > 100000 {
		return Invalid
	}
	if s.Units > line.Required-line.Drawn {
		return "excess"
	}
	line.Drawn += s.Units
	s.Status = "issued"
	return ""
}

// Cost and physical usage accrue together only on acknowledged dispatch.
func (j *Job) Consume(s *Slip) {
	j.Requirements[s.Ingredient].Used += s.Units
	j.MaterialCost += s.Units * s.Price
	s.Status = "consumed"
}

func (j *Job) Start(actor string, r Roster, today int) Fault {
	if j.Status != "planned" {
		return Conflict
	}
	if actor != r.Team {
		return Forbidden
	}
	if today < r.Day {
		return "early"
	}
	for _, line := range j.Requirements {
		if line.Used != line.Required {
			return "materials"
		}
	}
	j.Status = "running"
	return ""
}

type Disruption struct {
	Tool, Safety, Power, LostDays, Since int
}

func (d Disruption) Through(today int) Disruption {
	if d.Since != 0 {
		d.LostDays += today - d.Since
	}
	return d
}

func (j *Job) Pause(actor, team, kind string, today int) Fault {
	if j.Status != "running" {
		return Conflict
	}
	if actor != team {
		return Forbidden
	}
	switch kind {
	case "tool":
		j.Stops.Tool++
	case "safety":
		j.Stops.Safety++
	case "power":
		j.Stops.Power++
	default:
		return Invalid
	}
	j.Status, j.Stops.Since = "stopped", today
	return ""
}

func (j *Job) Resume(actor, team string, today int) Fault {
	if j.Status != "stopped" {
		return Conflict
	}
	if actor == team {
		return Forbidden
	}
	j.Stops = j.Stops.Through(today)
	j.Status, j.Stops.Since = "running", 0
	return ""
}

func (j *Job) Finish(actor, team string, units, minutes, today int) Fault {
	if j.Status != "running" {
		return Conflict
	}
	if actor != team {
		return Forbidden
	}
	if units < 0 || units > j.Target || minutes <= 0 {
		return Invalid
	}
	j.Yield, j.ActualMinutes, j.FinishDay = units, minutes, today
	j.Status = "testing"
	if units == 0 {
		j.Status = "waste"
	}
	return ""
}
