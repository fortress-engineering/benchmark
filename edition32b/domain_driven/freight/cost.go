// Package freight values completed deliveries and accounts for insurance.
package freight

import "sort"

type Delivery struct {
	Weight, Price, Units, Accepted, Promised, Discharge int
}

type Cost struct {
	Freight, LostValue, LateDays, DelayPenalty int
}

func (c Cost) Exposure() int { return c.LostValue + c.DelayPenalty }

func (d Delivery) cost(freight int) Cost {
	late := max(0, d.Discharge-d.Promised)
	return Cost{Freight: freight, LostValue: d.Price * (d.Units - d.Accepted), LateDays: late,
		DelayPenalty: d.Accepted * d.Price * min(20, late) / 100}
}

type Economics struct {
	Freight, Exposure, Filed, Recovered int
}

func (e Economics) Net() int { return e.Freight + e.Exposure - e.Recovered }

type Account struct {
	Destination, Driver, Receiver string
	Economics
}
type Charge struct {
	Trip      string
	Discharge int
	Cost
}

type Books struct {
	Trips      map[string]*Account
	Charges    map[string]Charge
	Claims     map[string]*Claim
	Claimed    map[string]string
	Statements map[string]Statement
}

func New() Books {
	return Books{map[string]*Account{}, map[string]Charge{}, map[string]*Claim{}, map[string]string{}, map[string]Statement{}}
}

type Completion struct {
	Trip, Destination, Driver, Receiver string
	Toll, KM, Rate                      int
	Deliveries                          map[string]Delivery
}

// Only completed deliveries enter the ledger. Cumulative floors ensure
// all rounding differences are included in the final freight allocation.
func (b Books) Post(run Completion) {
	ids := make([]string, 0, len(run.Deliveries))
	weight := 0
	for id, d := range run.Deliveries {
		ids = append(ids, id)
		weight += d.Weight
	}
	sort.Strings(ids)
	a := &Account{Destination: run.Destination, Driver: run.Driver, Receiver: run.Receiver}
	a.Freight = run.Toll + run.KM*run.Rate
	cumulative, posted := 0, 0
	for _, id := range ids {
		d := run.Deliveries[id]
		cumulative += d.Weight
		total := a.Freight * cumulative / weight
		cost := d.cost(total - posted)
		b.Charges[id] = Charge{run.Trip, d.Discharge, cost}
		a.Exposure += cost.Exposure()
		posted = total
	}
	b.Trips[run.Trip] = a
}
