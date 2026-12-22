package scheduler

import "network/wire"

type statement struct {
	Lane                                                       string
	Day, Issued, Active, Expired, Failed, Done, Occupied, Dead int
}

func (s *scheduler) snapshot(c wire.Command) wire.Result {
	if _, ok := s.Statements[c.ID]; ok {
		return result("duplicate")
	}
	if s.Lanes[c.Ref] == nil {
		return result("missing")
	}
	report := statement{Lane: c.Ref, Day: s.Today}
	for _, l := range s.Leases {
		if s.Workers[l.Worker].Lane != c.Ref {
			continue
		}
		report.Issued++
		switch l.Status {
		case "active":
			report.Active++
			continue
		case "expired":
			report.Expired++
		case "transient", "permanent":
			report.Failed++
		case "done":
			report.Done++
		}
		report.Occupied += l.Finished - l.Start + 1
	}
	for _, j := range s.Jobs {
		if j.Status == "dead" && s.Runs[j.Run].Lane == c.Ref {
			report.Dead++
		}
	}
	s.Statements[c.ID] = report
	return result("ok")
}

func (s *scheduler) history(c wire.Command) wire.Result {
	r, ok := s.Statements[c.ID]
	if !ok {
		return result("missing")
	}
	if c.Version == 1 {
		return row(c.ID, r.Lane, r.Day, r.Issued, r.Active, r.Expired, r.Failed, r.Done)
	}
	return row(c.ID, r.Lane, r.Day, r.Issued, r.Active, r.Expired, r.Failed, r.Done, r.Occupied, r.Dead)
}
