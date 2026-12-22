package books

type Cut struct {
	Day      int
	Status   string
	Included map[string]bool
	ByLine   map[string]string
}

type Entry struct {
	Cut, Line     string
	Delta, Target int64
	Status        string
}

func (line *Line) inService() bool { return line.Status == "live" || line.Status == "delivered" }

func (line *Line) target(day int) int64 {
	if line.Kind == "point" {
		if line.Delivery > 0 && line.Delivery <= day {
			return line.Allocation
		}
		return 0
	}
	duration := line.End - line.Start + 1
	elapsed := max(0, min(day-line.Start+1, duration))
	return line.Allocation * int64(elapsed) / int64(duration)
}

func (l *Ledger) Cut(id string, day int) string {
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
	l.Cuts[id] = &Cut{day, "open", included, map[string]string{}}
	l.OpenCut = id
	return ""
}

func (l *Ledger) Calculate(id, cut, lineID string) string {
	if l.Entries[id] != nil {
		return "duplicate"
	}
	c := l.Cuts[cut]
	if c == nil {
		return "missing"
	}
	if c.Status != "open" {
		return "conflict"
	}
	line := l.Lines[lineID]
	if line == nil {
		return "missing"
	}
	if !line.inService() || !c.Included[line.Agreement] {
		return "conflict"
	}
	if _, exists := c.ByLine[lineID]; exists {
		return "duplicate"
	}
	target := line.target(c.Day)
	l.Entries[id] = &Entry{cut, lineID, target - line.Sealed, target, "provisional"}
	c.ByLine[lineID] = id
	return ""
}

func (l *Ledger) Finish(id string, seal bool) string {
	c := l.Cuts[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "open" {
		return "conflict"
	}
	if seal {
		for key, line := range l.Lines {
			if c.Included[line.Agreement] && line.inService() && c.ByLine[key] == "" {
				return "incomplete"
			}
		}
		c.Status = "sealed"
		l.Closed = c.Day
		for lineID, entryID := range c.ByLine {
			e := l.Entries[entryID]
			e.Status = "final"
			// Each final delta telescopes to the difference between two
			// cumulative targets. Only sealing advances the baseline.
			l.Lines[lineID].Sealed = e.Target
		}
	} else {
		c.Status = "abandoned"
		for _, entryID := range c.ByLine {
			l.Entries[entryID].Status = "discarded"
		}
	}
	l.OpenCut = ""
	return ""
}

func (l *Ledger) Revenue(agreement string) int64 {
	var total int64
	for _, line := range l.Lines {
		if line.Agreement == agreement {
			total += line.Sealed
		}
	}
	return total
}

type Posting struct {
	Book, Agreement, Line string
	Delta                 int64
}

func (l *Ledger) Roll(id string) (map[string]Posting, string) {
	if l.Schema < 2 {
		return nil, "upgrade"
	}
	c := l.Cuts[id]
	if c == nil {
		return nil, "missing"
	}
	if c.Status != "sealed" {
		return nil, "conflict"
	}
	postings := map[string]Posting{}
	for line, entry := range c.ByLine {
		agreement := l.Lines[line].Agreement
		postings[entry] = Posting{l.Agreements[agreement].Book, agreement, line, l.Entries[entry].Delta}
	}
	return postings, ""
}
