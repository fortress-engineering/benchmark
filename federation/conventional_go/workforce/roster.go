package workforce

import "network/wire"

type office struct {
	Unit, Company, Supervisor string
	Limit                     int
	Holidays                  map[int]bool
}

type worker struct {
	Office, Identity, Status string
	Wage, Hours              int
}

type certificate struct {
	Worker, Activity, Status string
	Through                  int
}

type roster struct {
	Now          int
	Offices      map[string]*office
	Workers      map[string]*worker
	Certificates map[string]*certificate
	Leaves       map[string]*leave
	Shifts       map[string]*shift
}

// Roster plans shifts and certifies attendance on its own absolute clock.
func Roster(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	r := roster{
		Now: 1, Offices: map[string]*office{}, Workers: map[string]*worker{},
		Certificates: map[string]*certificate{}, Leaves: map[string]*leave{}, Shifts: map[string]*shift{},
	}
	restore(previous, "roster/1", &r)
	return finish(previous, "roster/1", &r, r.execute(c, call))
}

func (r *roster) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= r.Now {
			return result("stale")
		}
		if c.Day > 1000001 {
			return result("invalid")
		}
		r.Now = c.Day
	case "office":
		if r.Offices[c.ID] != nil {
			return result("duplicate")
		}
		if c.Amount < 1 || c.Amount > 1000000 {
			return result("invalid")
		}
		reply := contact(call, "charter", wire.Command{Op: "unit", ID: c.Ref})
		if reply.Code != "ok" {
			return reply
		}
		unit := fields(reply, c.Ref, 4)
		if unit[3] != "active" {
			return result("conflict")
		}
		r.Offices[c.ID] = &office{Unit: c.Ref, Company: unit[0], Supervisor: c.Actor, Limit: c.Amount, Holidays: map[int]bool{}}
	case "limit", "holiday", "load":
		return r.officeCommand(c)
	case "person":
		if r.Workers[c.ID] != nil {
			return result("duplicate")
		}
		if r.Offices[c.Ref] == nil {
			return result("missing")
		}
		for _, w := range r.Workers {
			if w.Identity == c.Actor {
				return result("duplicate")
			}
		}
		if !validTerms(c.Amount, c.Units) {
			return result("invalid")
		}
		r.Workers[c.ID] = &worker{Office: c.Ref, Identity: c.Actor, Status: "employed", Wage: c.Amount, Hours: c.Units}
	case "worker", "suspend", "restore", "revise", "week":
		return r.workerCommand(c)
	case "skill":
		if r.Certificates[c.ID] != nil {
			return result("duplicate")
		}
		if r.Workers[c.Ref] == nil {
			return result("missing")
		}
		if c.Day < calendarDay(r.Now) || c.Day > 365000 {
			return result("invalid")
		}
		r.Certificates[c.ID] = &certificate{Worker: c.Ref, Activity: c.Kind, Through: c.Day, Status: "current"}
	case "invalidate", "credential":
		cert := r.Certificates[c.ID]
		if cert == nil {
			return result("missing")
		}
		if c.Op == "credential" {
			return row(c.ID, "%s:%s:%d:%s", cert.Worker, cert.Activity, cert.Through, cert.Status)
		}
		if cert.Status != "current" {
			return result("conflict")
		}
		cert.Status = "revoked"
	case "request", "decide", "withdraw", "absence":
		return r.leaveCommand(c)
	case "shift", "offer", "retract", "publish", "cancel", "duty":
		return r.schedule(c)
	case "enter", "miss", "exit", "amend", "approve", "time", "record":
		return r.attendance(c, call)
	default:
		return result("unknown")
	}
	return result("ok")
}

func calendarDay(hour int) int { return 1 + (hour-1)/24 }

func (r *roster) officeCommand(c wire.Command) wire.Result {
	o := r.Offices[c.ID]
	if o == nil {
		return result("missing")
	}
	switch c.Op {
	case "limit":
		if c.Amount < 1 || c.Amount > 1000000 {
			return result("invalid")
		}
		if c.Amount < o.Limit {
			occupancy := map[int]int{}
			for _, s := range r.Shifts {
				if s.Office == c.ID && s.committed() {
					for h := s.Start; h < s.End; h++ {
						occupancy[h]++
						if occupancy[h] > c.Amount {
							return result("capacity")
						}
					}
				}
			}
		}
		o.Limit = c.Amount
	case "holiday":
		if c.Day < 1 || c.Day > 365000 {
			return result("invalid")
		}
		if o.Holidays[c.Day] {
			return result("duplicate")
		}
		o.Holidays[c.Day] = true
	case "load":
		if c.Day < 1 || c.Day > 1000000 {
			return result("invalid")
		}
		values := map[string]string{}
		for id, s := range r.Shifts {
			if s.Office == c.ID && s.committed() && s.Start <= c.Day && c.Day < s.End {
				values[id] = s.Worker + ":" + s.Activity + ":" + s.Status
			}
		}
		return rows(values)
	}
	return result("ok")
}

func validTerms(wage, hours int) bool {
	return wage >= 1 && wage <= 1000000 && hours >= 1 && hours <= 48
}

func (r *roster) workerCommand(c wire.Command) wire.Result {
	w := r.Workers[c.ID]
	if w == nil {
		return result("missing")
	}
	switch c.Op {
	case "worker":
		return row(c.ID, "%s:%s:%d:%d:%s", w.Office, w.Identity, w.Wage, w.Hours, w.Status)
	case "week":
		return r.week(c.ID, c.Day)
	case "restore":
		if w.Status != "suspended" {
			return result("conflict")
		}
		w.Status = "employed"
	case "suspend", "revise":
		if w.Status != "employed" {
			return result("conflict")
		}
		if c.Op == "suspend" {
			w.Status = "suspended"
			break
		}
		if !validTerms(c.Amount, c.Units) {
			return result("invalid")
		}
		w.Wage, w.Hours = c.Amount, c.Units
	}
	return result("ok")
}
