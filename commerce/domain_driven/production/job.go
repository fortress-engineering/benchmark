package production

import "network/decision"

type Job struct {
	Plan
	Site, Team, SKU, Status         string
	ShiftDay, Reserved, Rate        int
	Needs                           map[string]*Need
	Slips                           map[string]*Slip
	Stops                           Disruptions
	ActualMinutes, Yield, FinishDay int
	Inspection                      Inspection
}

func (j *Job) require(status string) decision.Code {
	if j == nil {
		return decision.Missing
	}
	if j.Status != status {
		return decision.Conflict
	}
	return decision.OK
}

func (j *Job) operatedBy(status, actor string) decision.Code {
	if d := j.require(status); d != decision.OK {
		return d
	}
	if actor != j.Team {
		return decision.Forbidden
	}
	return decision.OK
}

func (j *Job) Start(actor string, today int) decision.Code {
	if d := j.operatedBy("planned", actor); d != decision.OK {
		return d
	}
	if today < j.ShiftDay {
		return "early"
	}
	for _, need := range j.Needs {
		if need.Used != need.Required {
			return "materials"
		}
	}
	j.Status = "running"
	return decision.OK
}

type Disruptions struct {
	Tool, Safety, Power int
	Lost, Since         int
}

func (s Disruptions) Days(today int) int {
	if s.Since != 0 {
		return s.Lost + today - s.Since
	}
	return s.Lost
}

func (j *Job) Pause(actor, kind string, today int) decision.Code {
	if d := j.operatedBy("running", actor); d != decision.OK {
		return d
	}
	switch kind {
	case "tool":
		j.Stops.Tool++
	case "safety":
		j.Stops.Safety++
	case "power":
		j.Stops.Power++
	default:
		return decision.Invalid
	}
	j.Stops.Since, j.Status = today, "stopped"
	return decision.OK
}

func (j *Job) Resume(actor string, today int) decision.Code {
	if d := j.require("stopped"); d != decision.OK {
		return d
	}
	if actor == j.Team {
		return decision.Forbidden
	}
	j.Stops.Lost, j.Stops.Since = j.Stops.Days(today), 0
	j.Status = "running"
	return decision.OK
}

func (j *Job) Finish(actor string, yield, minutes, today int) decision.Code {
	if d := j.operatedBy("running", actor); d != decision.OK {
		return d
	}
	if yield < 0 || yield > j.Target || minutes < 1 {
		return decision.Invalid
	}
	j.ActualMinutes, j.Yield, j.FinishDay = minutes, yield, today
	j.Status = "waste"
	if yield > 0 {
		j.Status = "testing"
		j.Inspection.Samples = map[string]Sample{}
	}
	return decision.OK
}
