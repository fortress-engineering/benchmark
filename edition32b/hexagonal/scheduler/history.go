package scheduler

import "network/application"

type Statement struct {
	Lane                                                       string
	Day, Issued, Active, Expired, Failed, Done, Occupied, Dead int
}

func (o *Office) Snapshot(id, lane string) application.Status {
	if _, exists := o.Statements[id]; exists {
		return application.Duplicate
	}
	if o.Lanes[lane] == nil {
		return application.Missing
	}
	s := Statement{Lane: lane, Day: o.Today}
	for _, l := range o.Leases {
		if o.Workers[l.Worker].Lane != lane {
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
	for _, j := range o.Jobs {
		if o.Runs[j.Run].Lane == lane && j.Status == "dead" {
			s.Dead++
		}
	}
	o.Statements[id] = s
	return application.OK
}
