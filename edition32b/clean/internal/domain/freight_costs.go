package domain

import "slices"

func (j *Journey) Finish(loads Manifest, lane Lane, v Vehicle) Fault {
	if j.Status != "arrived" {
		return Conflict
	}
	ids := make([]string, 0, len(loads))
	for id, c := range loads {
		if c.Status != "stocked" && c.Status != "lost" {
			return Waiting
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	j.Freight = lane.Toll + lane.Distance*v.Rate
	weight, allocated := 0, 0
	for _, id := range ids {
		c := loads[id]
		weight += c.Weight()
		cumulative := j.Freight * weight / j.Weight
		c.Freight = cumulative - allocated
		allocated = cumulative
	}
	j.Status = "complete"
	return ""
}

type CargoCost struct{ Freight, LostValue, LateDays, DelayPenalty int }

func (v CargoCost) Exposure() int { return v.LostValue + v.DelayPenalty }

func (c Cargo) Cost(j *Journey) (*CargoCost, Fault) {
	if j.Status != "complete" || c.Status == "cancelled" {
		return nil, Conflict
	}
	late := max(0, c.Discharge-c.Promised)
	return &CargoCost{
		Freight: c.Freight, LostValue: c.Price * (c.Units - c.Accepted),
		LateDays: late, DelayPenalty: c.Price * c.Accepted * min(20, late) / 100,
	}, ""
}

type Economics struct{ Freight, Exposure, Filed, Recovered int }

func (e Economics) NetCost() int { return e.Freight + e.Exposure - e.Recovered }

func (e *Economics) Include(cost CargoCost, claim *FreightClaim) {
	e.Freight += cost.Freight
	e.Exposure += cost.Exposure()
	if claim != nil {
		e.Filed += claim.Claimed
		e.Recovered += claim.Recovery
	}
}

type FreightStatement struct {
	Terminal   string
	Day, Count int
	Economics
}
