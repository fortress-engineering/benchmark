package count

import "network/application"

func (o *Office) independent(s *Sheet, actor string) bool {
	if s.Planner == actor || s.Analyst == actor {
		return false
	}
	for _, id := range s.Bins {
		if o.Bins[id].involved(actor) {
			return false
		}
	}
	return true
}

func (o *Office) Investigate(id, actor, cause string) application.Status {
	s := o.Sheets[id]
	if s == nil {
		return application.Missing
	}
	if s.Status != "exceptional" {
		return application.Conflict
	}
	if !o.independent(s, actor) {
		return application.Forbidden
	}
	switch cause {
	case "loss":
		if s.Delta >= 0 {
			return "mismatch"
		}
	case "surplus":
		if s.Delta <= 0 {
			return "mismatch"
		}
	case "mispick":
	default:
		return application.Invalid
	}
	s.Cause, s.Analyst, s.Status = cause, actor, "submitted"
	return application.OK
}

func (o *Office) Approve(id, actor string) application.Status {
	s := o.Sheets[id]
	if s == nil {
		return application.Missing
	}
	if s.Status != "submitted" {
		return application.Conflict
	}
	if !o.independent(s, actor) {
		return application.Forbidden
	}
	s.Supervisor, s.Status = actor, "approved"
	return application.OK
}

func (o *Office) Abandon(id, actor string) application.Status {
	s := o.Sheets[id]
	if s == nil {
		return application.Missing
	}
	switch s.Status {
	case "counting", "submitted", "exceptional", "obsolete":
	default:
		return application.Conflict
	}
	if s.Planner != actor {
		return application.Forbidden
	}
	s.Status = "abandoned"
	o.Lines[s.Line].Open = ""
	return application.OK
}
