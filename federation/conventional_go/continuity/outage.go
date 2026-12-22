package continuity

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"network/wire"
)

type outageRegister struct {
	Now        int
	Facilities map[string]*facility
	Incidents  map[string]*incident
}

type facility struct {
	Asset, Unit, Custodian, Kind, Status string
	Rate, Downtime                       int
	Consumers                            map[string]bool
}

// Outage handles one command at the field authority's current hour.
func Outage(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var s outageRegister
	if previous == nil {
		s = outageRegister{Now: 1, Facilities: make(map[string]*facility), Incidents: make(map[string]*incident)}
	} else if err := json.Unmarshal(previous, &s); err != nil || s.Now < 1 || s.Facilities == nil || s.Incidents == nil {
		panic("invalid outage snapshot")
	}
	return finish(previous, &s, s.execute(c, call))
}

func (s *outageRegister) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Now {
			return result("stale")
		}
		if c.Day > 1_000_000 {
			return result("invalid")
		}
		for id := range s.affected() {
			s.Facilities[id].Downtime += c.Day - s.Now
		}
		s.Now = c.Day
		return result("ok")
	case "ledger":
		active, loss := 0, 0
		for _, f := range s.Facilities {
			if f.Status == "operating" {
				active++
			}
			loss += f.Downtime * f.Rate
		}
		return row("loss", fmt.Sprintf("%d:%d:%d:%d", s.Now, active, len(s.affected()), loss))
	case "commission":
		return s.commission(c, call)
	case "impact":
		return s.impact()
	case "facility", "suspend", "reopen", "depend", "isolate", "critical":
		return s.location(c)
	case "report":
		return s.report(c)
	case "overdue":
		return s.overdue()
	case "event", "triage", "dispatch", "recall", "begin", "restore", "verify", "finding":
		return s.handleIncident(c, call)
	default:
		return result("unknown")
	}
}

func (s *outageRegister) commission(c wire.Command, call wire.Call) wire.Result {
	if s.Facilities[c.ID] != nil {
		return result("duplicate")
	}
	for _, f := range s.Facilities {
		if f.Asset == c.Ref {
			return result("duplicate")
		}
	}
	if c.Amount < 1 || c.Amount > 1_000_000 || (c.Kind != "power" && c.Kind != "data") {
		return result("invalid")
	}
	asset, r := projection(call, "assets", "register", c.Ref, 7)
	if r.Code != "ok" {
		return r
	}
	if asset[5] != "active" {
		return result("conflict")
	}
	s.Facilities[c.ID] = &facility{Asset: c.Ref, Unit: asset[2], Custodian: c.Actor, Kind: c.Kind, Rate: c.Amount, Status: "operating", Consumers: make(map[string]bool)}
	return result("ok")
}

func (s *outageRegister) location(c wire.Command) wire.Result {
	f := s.Facilities[c.ID]
	if f == nil {
		return result("missing")
	}
	switch c.Op {
	case "facility":
		return row(c.ID, fmt.Sprintf("%s:%s:%s:%d:%s:%s:%d", f.Asset, f.Unit, f.Custodian, f.Rate, f.Kind, f.Status, f.Downtime))
	case "isolate":
		supplier := s.Facilities[c.Ref]
		if supplier == nil || !supplier.Consumers[c.ID] {
			return result("missing")
		}
		delete(supplier.Consumers, c.ID)
		return result("ok")
	case "suspend", "reopen":
		before, after := "operating", "suspended"
		if c.Op == "reopen" {
			before, after = after, before
		}
		if f.Status != before {
			return result("conflict")
		}
		if s.hasIncident(c.ID) {
			return result("busy")
		}
		if len(f.Consumers) > 0 {
			return result("linked")
		}
		for _, supplier := range s.Facilities {
			if supplier.Consumers[c.ID] {
				return result("linked")
			}
		}
		f.Status = after
		return result("ok")
	}
	if f.Status != "operating" {
		return result("conflict")
	}
	if c.Op == "critical" {
		consumers := make(map[string]string)
		for id, hops := range s.distances(c.ID) {
			if hops > 0 {
				consumers[id] = strconv.Itoa(hops)
			}
		}
		return rows(consumers)
	}
	supplier := s.Facilities[c.Ref]
	if supplier == nil {
		return result("missing")
	}
	if supplier.Status != "operating" {
		return result("conflict")
	}
	if supplier.Consumers[c.ID] {
		return result("duplicate")
	}
	if _, cycle := s.distances(c.ID)[c.Ref]; cycle {
		return result("cycle")
	}
	affected := s.affected()
	if _, busy := affected[c.ID]; busy {
		return result("busy")
	}
	if _, busy := affected[c.Ref]; busy {
		return result("busy")
	}
	supplier.Consumers[c.ID] = true
	return result("ok")
}

// distances traverses supplier -> consumer links breadth first. Seed all
// origins at once for a union, or just one to trace an individual cause.
func (s *outageRegister) distances(origins ...string) map[string]int {
	hops := make(map[string]int)
	queue := origins
	for _, id := range origins {
		hops[id] = 0
	}
	for head := 0; head < len(queue); head++ {
		id := queue[head]
		for next := range s.Facilities[id].Consumers {
			if _, seen := hops[next]; seen {
				continue
			}
			hops[next] = hops[id] + 1
			queue = append(queue, next)
		}
	}
	return hops
}

func (s *outageRegister) affected() map[string]int {
	var origins []string
	for _, e := range s.Incidents {
		if e.Status != "closed" {
			origins = append(origins, e.Facility)
		}
	}
	return s.distances(origins...)
}

func (s *outageRegister) impact() wire.Result {
	causes := make(map[string][]string)
	for id, e := range s.Incidents {
		if e.Status == "closed" {
			continue
		}
		for at := range s.distances(e.Facility) {
			causes[at] = append(causes[at], id)
		}
	}
	out := make(map[string]string)
	for at, ids := range causes {
		sort.Strings(ids)
		out[at] = strings.Join(ids, ",")
	}
	return rows(out)
}
