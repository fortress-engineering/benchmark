package domain

func (s *CountSheet) Submit(actor string, p CountPolicy) Fault {
	if s.Status != "counting" {
		return Conflict
	}
	if actor != s.Planner {
		return Forbidden
	}
	e := s.Exposure()
	if e.Bins == 0 {
		return "empty"
	}
	if e.Unfinished > 0 {
		return "pending"
	}
	if !physical(e.Units) {
		return Invalid
	}
	if e.Units < s.Reserved {
		return Shortage
	}
	s.CountVariance = p.Compare(s.Before, e.Units)
	s.Status = "submitted"
	if !s.Within {
		s.Status = "exceptional"
	}
	return ""
}

func (s CountSheet) independent(actor string) bool {
	if actor == s.Planner || actor == s.Analyst {
		return false
	}
	for _, b := range s.Bins {
		if b.Participated(actor) {
			return false
		}
	}
	return true
}

func (s *CountSheet) Investigate(actor, cause string) Fault {
	if s.Status != "exceptional" {
		return Conflict
	}
	if !s.independent(actor) {
		return Forbidden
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
		return Invalid
	}
	s.Cause, s.Analyst, s.Status = cause, actor, "submitted"
	return ""
}

func (s *CountSheet) Approve(actor string) Fault {
	if s.Status != "submitted" {
		return Conflict
	}
	if !s.independent(actor) {
		return Forbidden
	}
	s.Supervisor, s.Status = actor, "approved"
	return ""
}

func (s *CountSheet) Abandon(actor string) Fault {
	switch s.Status {
	case "counting", "submitted", "exceptional", "obsolete":
	default:
		return Conflict
	}
	if actor != s.Planner {
		return Forbidden
	}
	s.Status = "abandoned"
	return ""
}
