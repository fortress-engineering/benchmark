package application

import "network/internal/domain"

func (f *Fleet) insurance(c Command) domain.Fault {
	if c.Op == "settle" {
		claim := f.Claims[c.ID]
		if claim == nil {
			return missing
		}
		return claim.Settle(c.Actor, c.Amount)
	}
	if f.Claims[c.ID] != nil {
		return duplicate
	}
	load := f.Cargo[c.Ref]
	if load == nil {
		return missing
	}
	claim := &domain.FreightClaim{Cargo: c.Ref, Filer: c.Actor, Deductible: c.Amount}
	if err := load.File(c.ID, f.Trips[load.Trip], claim, f.Today); err != "" {
		return err
	}
	f.Claims[c.ID] = claim
	return ""
}

// Select either one completed journey or all completed inbound trips.
// Aggregate each eligible cargo just once even for a terminal-wide seal.
func (f *Fleet) summarize(trip, terminal string) domain.FreightStatement {
	s := domain.FreightStatement{Terminal: terminal, Day: f.Today}
	included := make(map[string]bool)
	for id, j := range f.Trips {
		if j.Status != "complete" || (trip != "" && id != trip) || (terminal != "" && f.Lanes[j.Lane].Destination != terminal) {
			continue
		}
		included[id] = true
		s.Count++
	}
	for _, load := range f.Cargo {
		if !included[load.Trip] {
			continue
		}
		if cost, err := load.Cost(f.Trips[load.Trip]); err == "" {
			s.Include(*cost, f.Claims[load.Claim])
		}
	}
	return s
}

func (f *Fleet) seal(id, terminal string) domain.Fault {
	if f.Statements[id] != nil {
		return duplicate
	}
	if f.Terminals[terminal] == nil {
		return missing
	}
	s := f.summarize("", terminal)
	f.Statements[id] = &s
	return ""
}

func (f *Fleet) report(c Command) Result {
	id := c.ID
	switch c.Op {
	case "path":
		if f.Terminals[c.Site] == nil || f.Terminals[c.Ref] == nil {
			return outcome(missing)
		}
		path, err := f.Path(c.Site, c.Ref, c.Kind)
		if err != "" {
			return outcome(err)
		}
		return read(c.Site, path)
	case "schedule":
		d := f.Drivers[id]
		if d == nil {
			return outcome(missing)
		}
		return Result{Key: id, View: f.Trips.Schedule(id, *d, f.Today, nil)}
	case "trip":
		return read(id, f.Trips[id])
	case "climate":
		j := f.Trips[id]
		if j == nil {
			return outcome(missing)
		}
		return read(id, &j.Climate)
	case "handling":
		t := f.Terminals[id]
		if t == nil {
			return outcome(missing)
		}
		return Result{Key: id, View: t.Handling(c.Day)}
	case "cargo":
		return read(id, f.Cargo[id])
	case "cost":
		load := f.Cargo[id]
		if load == nil {
			return outcome(missing)
		}
		cost, err := load.Cost(f.Trips[load.Trip])
		if err != "" {
			return outcome(err)
		}
		return read(id, cost)
	case "economics":
		j := f.Trips[id]
		if j == nil {
			return outcome(missing)
		}
		if j.Status != "complete" {
			return outcome(domain.Conflict)
		}
		return Result{Key: id, View: f.summarize(id, "").Economics}
	case "statement":
		return read(id, f.Statements[id])
	}
	return outcome(unknown)
}
