package reporting

type reportingCut struct {
	Day        int
	Status     string
	Count      int
	Included   map[string]bool `json:",omitempty"`
	Entries    map[string]*movement
	Calculated map[string]bool
}

type movement struct {
	Line          string
	Delta, Target int64
	Status        string
}

func (l *revenueLedger) openCut(id string, day int) string {
	if l.Cuts[id] != nil {
		return "duplicate"
	}
	if l.OpenCut != "" {
		return "pending"
	}
	if day <= l.Closed || day > l.Today {
		return "invalid"
	}
	included := map[string]bool{}
	for key, a := range l.Agreements {
		if a.Status == "submitted" {
			return "pending"
		}
		if a.Status == "active" {
			included[key] = true
		}
	}
	l.Cuts[id] = &reportingCut{Day: day, Status: "open", Count: len(included), Included: included, Entries: map[string]*movement{}, Calculated: map[string]bool{}}
	l.OpenCut = id
	return ""
}

func (l *revenueLedger) calculate(id, cut, line string) string {
	if _, exists := l.EntryCuts[id]; exists {
		return "duplicate"
	}
	period := l.Cuts[cut]
	if period == nil {
		return "missing"
	}
	if period.Status != "open" {
		return "conflict"
	}
	agreement, exists := l.LineOwners[line]
	if !exists {
		return "missing"
	}
	obligation := l.Agreements[agreement].Lines[line]
	if !period.Included[agreement] || (obligation.Status != "live" && obligation.Status != "delivered") {
		return "conflict"
	}
	if period.Calculated[line] {
		return "duplicate"
	}
	target := obligation.cumulative(period.Day)
	period.Entries[id] = &movement{Line: line, Delta: target - obligation.Sealed, Target: target, Status: "provisional"}
	period.Calculated[line] = true
	l.EntryCuts[id] = cut
	return ""
}

func (l *revenueLedger) closeCut(id string, seal bool) string {
	period := l.Cuts[id]
	if period == nil {
		return "missing"
	}
	if period.Status != "open" {
		return "conflict"
	}
	if seal {
		for key := range period.Included {
			for name, line := range l.Agreements[key].Lines {
				if (line.Status == "live" || line.Status == "delivered") && !period.Calculated[name] {
					return "incomplete"
				}
			}
		}
		for _, m := range period.Entries {
			m.Status = "final"
			l.Agreements[l.LineOwners[m.Line]].Lines[m.Line].Sealed = m.Target
		}
		period.Status = "sealed"
		l.Closed = period.Day
	} else {
		period.Status = "abandoned"
		for _, m := range period.Entries {
			m.Status = "discarded"
		}
	}
	// Only the count and individual movements remain observable after close.
	period.Included = nil
	period.Calculated = nil
	l.OpenCut = ""
	return ""
}
