package sourcing

import "network/decision"

type Tender struct {
	Plan, Actor, Status, Winner string
	Units, Deadline             int
	// Each supplier may make only one offer.
	Offers map[string]Quote
}
type Quote struct {
	ID, Agreement, Vendor      string
	Price, Gross, Tax, Arrival int
}
type Desk struct {
	Register
	Plans    Plans
	Tenders  map[string]*Tender
	QuoteIDs map[string]bool
}

func New() Desk {
	return Desk{
		Register: Register{Vendors: map[string]*Vendor{}, Agreements: map[string]*Agreement{}},
		Plans:    Plans{}, Tenders: map[string]*Tender{}, QuoteIDs: map[string]bool{},
	}
}
func (s Desk) Solicit(id, plan, actor string, units, deadline, today int) decision.Code {
	if s.Tenders[id] != nil {
		return decision.Duplicate
	}
	if d := s.Plans[plan].reserve(units, deadline, today); d != decision.OK {
		return d
	}
	s.Tenders[id] = &Tender{Plan: plan, Actor: actor, Status: "bidding", Units: units, Deadline: deadline, Offers: map[string]Quote{}}
	return decision.OK
}
func (t *Tender) bidding() decision.Code {
	if t == nil {
		return decision.Missing
	}
	if t.Status != "bidding" {
		return decision.Conflict
	}
	return decision.OK
}
func (s Desk) Withdraw(id, actor string) decision.Code {
	t := s.Tenders[id]
	if d := t.bidding(); d != decision.OK {
		return d
	}
	if t.Actor != actor {
		return decision.Forbidden
	}
	t.Status = "withdrawn"
	s.Plans[t.Plan].Observation = Observation{}
	return decision.OK
}

func (s Desk) Bid(id, tender, key string, price, arrival, today int) decision.Code {
	if s.QuoteIDs[id] {
		return decision.Duplicate
	}
	t := s.Tenders[tender]
	if d := t.bidding(); d != decision.OK {
		return d
	}
	a := s.Agreements[key]
	if d := s.applicable(a, s.Plans[t.Plan].SKU, today); d != decision.OK {
		return d
	}
	if today > t.Deadline {
		return "late"
	}
	if t.Units%a.Lot != 0 || price < 1 || price > a.Price || arrival <= t.Deadline {
		return decision.Invalid
	}
	if _, ok := t.Offers[a.Vendor]; ok {
		return decision.Duplicate
	}
	net := t.Units * price
	tax := (net*a.Rate + 5000) / 10000
	t.Offers[a.Vendor] = Quote{ID: id, Vendor: a.Vendor, Agreement: key, Price: price, Gross: net + tax, Tax: tax, Arrival: arrival}
	s.QuoteIDs[id] = true
	return decision.OK
}
func (q Quote) beats(b Quote) bool {
	if q.Gross != b.Gross {
		return q.Gross < b.Gross
	}
	if q.Arrival != b.Arrival {
		return q.Arrival < b.Arrival
	}
	return q.ID < b.ID
}

// Delinquencies reflects all outstanding bills at the selection date.
type Delinquencies map[string]bool

func (s Desk) Rank(id string, today int, overdue Delinquencies) (Quote, decision.Code) {
	t := s.Tenders[id]
	var best Quote
	if d := t.bidding(); d != decision.OK {
		return best, d
	}
	for vendor, q := range t.Offers {
		v := s.Vendors[vendor]
		if overdue[vendor] || q.Gross > v.Limit-v.Exposure || s.applicable(s.Agreements[q.Agreement], s.Plans[t.Plan].SKU, today) != decision.OK {
			continue
		}
		if best.ID == "" || q.beats(best) {
			best = q
		}
	}
	if best.ID == "" {
		return best, "empty"
	}
	return best, decision.OK
}

type Award struct {
	Quote
	Site, SKU   string
	Units, Days int
}

func (s Desk) Award(id, actor string, today int, overdue Delinquencies) (Award, decision.Code) {
	t := s.Tenders[id]
	if d := t.bidding(); d != decision.OK {
		return Award{}, d
	}
	if today <= t.Deadline {
		return Award{}, "early"
	}
	if actor == t.Actor {
		return Award{}, decision.Forbidden
	}
	q, d := s.Rank(id, today, overdue)
	if d != decision.OK {
		return Award{}, d
	}
	t.Winner, t.Status = q.ID, "awarded"
	v := s.Vendors[q.Vendor]
	v.Exposure += q.Gross
	p := s.Plans[t.Plan]
	return Award{Quote: q, Site: p.Site, SKU: p.SKU, Units: t.Units, Days: v.Days}, decision.OK
}
