// Package production owns shift commitments and the work orders executed on them.
package production

import (
	"network/decision"
	"network/engineering"
)

type Floor struct {
	Shifts             map[string]*Shift
	Jobs               map[string]*Job
	SlipJob, SampleJob map[string]string
}

func New() Floor {
	return Floor{Shifts: map[string]*Shift{}, Jobs: map[string]*Job{}, SlipJob: map[string]string{}, SampleJob: map[string]string{}}
}

type Shift struct {
	Site, Team               string
	Day, Minutes, Free, Rate int
}

func (f Floor) Roster(id, site, team string, day, minutes, rate, today int) decision.Code {
	if f.Shifts[id] != nil {
		return decision.Duplicate
	}
	if day < today || day > 365000 || minutes <= 0 || rate <= 0 {
		return decision.Invalid
	}
	for _, s := range f.Shifts {
		if s.Day == day && s.Team == team {
			return decision.Duplicate
		}
	}
	f.Shifts[id] = &Shift{Site: site, Team: team, Day: day, Minutes: minutes, Free: minutes, Rate: rate}
	return decision.OK
}

type Plan struct {
	Recipe, Shift, Planner string
	Target, Due            int
}

func (f Floor) Schedule(id string, p Plan, revision *engineering.Revision, today int) decision.Code {
	if f.Jobs[id] != nil {
		return decision.Duplicate
	}
	if d := revision.Active(); d != decision.OK {
		return d
	}
	s := f.Shifts[p.Shift]
	if s == nil {
		return decision.Missing
	}
	if s.Day < today {
		return "late"
	}
	bill, d := revision.Standard(p.Target)
	if d != decision.OK {
		return d
	}
	if p.Due < s.Day || p.Due > 365000 {
		return decision.Invalid
	}
	minutes := revision.Minutes * p.Target
	if minutes > s.Free {
		return "capacity"
	}
	j := &Job{
		Plan: p, Site: s.Site, Team: s.Team, ShiftDay: s.Day, SKU: revision.SKU,
		Reserved: minutes, Rate: s.Rate, Status: "planned",
		Needs: map[string]*Need{}, Slips: map[string]*Slip{},
	}
	for key, line := range bill {
		j.Needs[key] = &Need{SKU: line.SKU, Required: line.Required, Standard: line.Cost}
	}
	s.Free -= minutes
	f.Jobs[id] = j
	return decision.OK
}

func (f Floor) Cancel(id, actor string) decision.Code {
	j := f.Jobs[id]
	if d := j.require("planned"); d != decision.OK {
		return d
	}
	if len(j.Slips) > 0 {
		return decision.Conflict
	}
	if actor != j.Planner {
		return decision.Forbidden
	}
	f.Shifts[j.Shift].Free += j.Reserved
	j.Status = "cancelled"
	return decision.OK
}
