package freight

import "network/decision"

type Claim struct {
	Cargo, Filer, Insurer, Status string
	Deductible, Claimed, Recovery int
}

// The application supplies cargo existence separately. A cancelled or
// unfinished consignment has no charge, but is still a known consignment.
func (b Books) File(id, cargo, actor string, deductible, today int, known bool) decision.Code {
	if b.Claims[id] != nil {
		return decision.Duplicate
	}
	if !known {
		return decision.Missing
	}
	charge, posted := b.Charges[cargo]
	if !posted {
		return decision.Conflict
	}
	if _, exists := b.Claimed[cargo]; exists {
		return decision.Duplicate
	}
	a := b.Trips[charge.Trip]
	if actor == a.Driver || actor == a.Receiver {
		return decision.Forbidden
	}
	if deductible < 0 || deductible > 1000000 {
		return decision.Invalid
	}
	excess := charge.Exposure() - deductible
	if excess <= 0 {
		return "excluded"
	}
	if today > charge.Discharge+30 {
		return "late"
	}
	b.Claims[id] = &Claim{Cargo: cargo, Filer: actor, Status: "filed", Deductible: deductible, Claimed: excess}
	b.Claimed[cargo] = id
	a.Filed += excess
	return decision.OK
}

func (b Books) Settle(id, actor string, recovery int) decision.Code {
	c := b.Claims[id]
	if c == nil {
		return decision.Missing
	}
	if c.Status != "filed" {
		return decision.Conflict
	}
	if actor == c.Filer {
		return decision.Forbidden
	}
	if recovery < 0 || recovery > c.Claimed {
		return decision.Invalid
	}
	c.Insurer, c.Recovery, c.Status = actor, recovery, "settled"
	b.Trips[b.Charges[c.Cargo].Trip].Recovered += recovery
	return decision.OK
}

type Statement struct {
	Terminal   string
	Day, Count int
	Economics
}

func (b Books) Seal(id, terminal string, today int, known bool) decision.Code {
	if _, exists := b.Statements[id]; exists {
		return decision.Duplicate
	}
	if !known {
		return decision.Missing
	}
	s := Statement{Terminal: terminal, Day: today}
	for _, a := range b.Trips {
		if a.Destination != terminal {
			continue
		}
		s.Count++
		s.Freight += a.Freight
		s.Exposure += a.Exposure
		s.Filed += a.Filed
		s.Recovered += a.Recovered
	}
	b.Statements[id] = s
	return decision.OK
}
