package plant

import "network/application"

type Disruption struct {
	Tool, Safety, Power int
	LostDays, PausedOn  int
}

func (d Disruption) Days(today int) int {
	if d.PausedOn > 0 {
		return d.LostDays + today - d.PausedOn
	}
	return d.LostDays
}

func (f *Factory) teamJob(id, actor, status string) (*Job, application.Status) {
	j := f.Jobs[id]
	if s := j.require(status); s != application.OK {
		return nil, s
	}
	if actor != f.Shifts[j.Shift].Team {
		return nil, application.Forbidden
	}
	return j, application.OK
}

func (f *Factory) Start(id, actor string) application.Status {
	j, s := f.teamJob(id, actor, "planned")
	if s != application.OK {
		return s
	}
	if f.Today < f.Shifts[j.Shift].Day {
		return "early"
	}
	for _, n := range j.Needs {
		if n.Used != n.Required {
			return "materials"
		}
	}
	j.Status = "running"
	return application.OK
}

func (f *Factory) Pause(id, actor, kind string) application.Status {
	j, s := f.teamJob(id, actor, "running")
	if s != application.OK {
		return s
	}
	switch kind {
	case "tool":
		j.Stops.Tool++
	case "safety":
		j.Stops.Safety++
	case "power":
		j.Stops.Power++
	default:
		return application.Invalid
	}
	j.Stops.PausedOn, j.Status = f.Today, "stopped"
	return application.OK
}

func (f *Factory) Resume(id, actor string) application.Status {
	j := f.Jobs[id]
	if s := j.require("stopped"); s != application.OK {
		return s
	}
	if f.Shifts[j.Shift].Team == actor {
		return application.Forbidden
	}
	j.Stops.LostDays = j.Stops.Days(f.Today)
	j.Stops.PausedOn, j.Status = 0, "running"
	return application.OK
}

func (f *Factory) Finish(id, actor string, yield, minutes int) application.Status {
	j, s := f.teamJob(id, actor, "running")
	if s != application.OK {
		return s
	}
	if yield < 0 || yield > j.Target || minutes <= 0 {
		return application.Invalid
	}
	j.Yield, j.ActualMinutes, j.FinishDay = yield, minutes, f.Today
	j.Status = "testing"
	if yield == 0 {
		j.Status = "waste"
	}
	return application.OK
}
