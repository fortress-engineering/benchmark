package domain

type CountBin struct {
	Sheet, Code, Status         string
	First, Second, Final        int
	Recorder, Checker, Resolver string
}

type CountSheet struct {
	Line, Planner, Status    string
	Opened, Before, Reserved int
	Bins                     map[string]*CountBin
	CountVariance
	Cause, Analyst, Supervisor string
	Posted                     int
}

func (s *CountSheet) AddBin(id, sheet, code string) Fault {
	if s.Status != "counting" {
		return Conflict
	}
	for _, b := range s.Bins {
		if b.Status != "empty" {
			return Conflict
		}
	}
	for _, b := range s.Bins {
		if b.Code == code {
			return "duplicate"
		}
	}
	if len(s.Bins) >= 100 {
		return "limit"
	}
	s.Bins[id] = &CountBin{Sheet: sheet, Code: code, Status: "empty"}
	return ""
}

func (b CountBin) Participated(actor string) bool {
	return actor == b.Recorder || actor == b.Checker || actor == b.Resolver
}

// The required state identifies which independent reading is being taken.
func (s *CountSheet) Record(id, required, actor string, units int) Fault {
	b := s.Bins[id]
	if s.Status != "counting" || b.Status != required {
		return Conflict
	}
	if actor == s.Planner || b.Participated(actor) {
		return Forbidden
	}
	if !physical(units) {
		return Invalid
	}
	switch required {
	case "empty":
		b.First, b.Recorder, b.Status = units, actor, "blind"
	case "blind":
		b.Second, b.Checker, b.Status = units, actor, "contested"
		if units == b.First {
			b.Final, b.Status = units, "agreed"
		}
	case "contested":
		b.Final, b.Resolver, b.Status = units, actor, "resolved"
	default:
		return Conflict
	}
	return ""
}

type CountExposure struct{ Bins, Unfinished, Contested, Resolved, Units int }

func (s CountSheet) Exposure() CountExposure {
	e := CountExposure{Bins: len(s.Bins)}
	for _, b := range s.Bins {
		switch b.Status {
		case "contested":
			e.Contested++
			e.Unfinished++
		case "empty", "blind":
			e.Unfinished++
		case "resolved":
			e.Resolved++
			e.Units += b.Final
		case "agreed":
			e.Units += b.Final
		}
	}
	return e
}
