package dispatch

import (
	"network/decision"
	"network/workflow"
)

type Statement struct {
	Lane                                                       string
	Day, Issued, Active, Expired, Failed, Done, Occupied, Dead int
}

func (b Board) Snapshot(id, lane string, today int, c workflow.Catalog) decision.Code {
	if _, ok := b.Statements[id]; ok {
		return decision.Duplicate
	}
	if b.Lanes[lane] == nil {
		return decision.Missing
	}
	s := Statement{Lane: lane, Day: today}
	for _, l := range b.Leases {
		if b.Workers[l.Worker].Lane != lane {
			continue
		}
		s.Issued++
		switch l.Status {
		case "active":
			s.Active++
			continue
		case "expired":
			s.Expired++
		case "transient", "permanent":
			s.Failed++
		case "done":
			s.Done++
		}
		s.Occupied += l.Finished - l.Start + 1
	}
	for _, r := range c.Runs {
		if r.Lane == lane {
			s.Dead += r.Progress().Dead
		}
	}
	b.Statements[id] = s
	return decision.OK
}
