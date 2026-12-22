package plant

import "network/application"

type Shift struct {
	Site, Team               string
	Day, Minutes, Free, Rate int
}

type Job struct {
	Recipe, Shift, Planner, Status                string
	Target, Due, ReservedMinutes, StandardLabor   int
	Needs                                         map[string]*Requirement
	ActualMinutes, Yield, FinishDay, MaterialCost int
	Stops                                         Disruption
	Quality                                       Quality
	Posting                                       string
}

func (j *Job) require(state string) application.Status {
	if j == nil {
		return application.Missing
	}
	if j.Status != state {
		return application.Conflict
	}
	return application.OK
}

func (f *Factory) Roster(id, site, team string, day, minutes, rate int) application.Status {
	if f.Shifts[id] != nil {
		return application.Duplicate
	}
	if day < f.Today || day > lastDay || minutes <= 0 || rate <= 0 {
		return application.Invalid
	}
	for _, s := range f.Shifts {
		if s.Team == team && s.Day == day {
			return application.Duplicate
		}
	}
	f.Shifts[id] = &Shift{Site: site, Team: team, Day: day, Minutes: minutes, Free: minutes, Rate: rate}
	return application.OK
}

func (f *Factory) Plan(id, recipe, shift string, target, due int, planner string) application.Status {
	if f.Jobs[id] != nil {
		return application.Duplicate
	}
	r := f.Recipes[recipe]
	if r == nil {
		return application.Missing
	}
	if r.Status != "active" {
		return application.Conflict
	}
	s := f.Shifts[shift]
	if s == nil {
		return application.Missing
	}
	if s.Day < f.Today {
		return "late"
	}
	needs, status := f.Standard(recipe, target)
	if status != application.OK {
		return status
	}
	if due < s.Day || due > lastDay {
		return application.Invalid
	}
	minutes := r.Minutes * target
	if minutes > s.Free {
		return "capacity"
	}
	s.Free -= minutes
	f.Jobs[id] = &Job{
		Recipe: recipe, Shift: shift, Planner: planner, Status: "planned", Target: target, Due: due,
		ReservedMinutes: minutes, StandardLabor: minutes * s.Rate, Needs: needs,
	}
	return application.OK
}

func (f *Factory) ScrapPlan(id, actor string) application.Status {
	j := f.Jobs[id]
	if s := j.require("planned"); s != application.OK {
		return s
	}
	for _, n := range j.Needs {
		if n.Drawn != 0 {
			return application.Conflict
		}
	}
	if actor != j.Planner {
		return application.Forbidden
	}
	f.Shifts[j.Shift].Free += j.ReservedMinutes
	j.Status = "cancelled"
	return application.OK
}
