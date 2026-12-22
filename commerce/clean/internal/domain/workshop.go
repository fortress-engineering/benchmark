package domain

type Shift struct {
	Site, Technician         string
	Day, Capacity, Remaining int
}

func (s Shift) Valid(today int) bool {
	return s.Day >= today && s.Day <= LastServiceDay && serviceQuantity(s.Capacity)
}

func (t Ticket) CanSchedule(change bool, target string, parts map[string]*Component) Fault {
	if !change {
		if t.Status != "accepted" {
			return Conflict
		}
		return ""
	}
	if t.Status != "scheduled" {
		return Conflict
	}
	for _, id := range t.Lines {
		status := parts[id].Status
		if status == "held" || status == "installed" {
			return Conflict
		}
	}
	if target == t.Visit {
		return Invalid
	}
	return ""
}

func (t *Ticket) Schedule(id string, next, previous *Shift, today int) Fault {
	if next.Site != t.Site {
		return "mismatch"
	}
	if next.Technician == t.Owner {
		return Forbidden
	}
	if next.Day < today {
		return "late"
	}
	if next.Remaining == 0 {
		return "capacity"
	}
	next.Remaining--
	if previous != nil {
		previous.Remaining++
	}
	t.Visit, t.Status = id, "scheduled"
	return ""
}

func (s Shift) CheckWork(actor string, today int) Fault {
	if actor != s.Technician {
		return Forbidden
	}
	if today < s.Day {
		return "early"
	}
	return ""
}

func (t *Ticket) Complete(actor string, today int, shift *Shift, parts map[string]*Component) Fault {
	if t.Status != "scheduled" {
		return Conflict
	}
	if f := shift.CheckWork(actor, today); f != "" {
		return f
	}
	for _, id := range t.Lines {
		status := parts[id].Status
		if status != "installed" && status != "withdrawn" {
			return "parts"
		}
	}
	t.Status = "repaired"
	return ""
}
