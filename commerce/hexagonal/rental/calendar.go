package rental

import "network/application"

type Rate struct {
	Class                   string
	Daily, Included, Excess int
}

func (r *Register) Rate(id, class string, daily, included, excess int) application.Status {
	if r.Rates[id] != nil {
		return application.Duplicate
	}
	if r.Classes[class] == nil {
		return application.Missing
	}
	if daily < 1 || daily > 100000 || included < 0 || included > 10000 || excess < 1 || excess > 10000 {
		return application.Invalid
	}
	r.Rates[id] = &Rate{class, daily, included, excess}
	return application.OK
}

type Slot struct {
	Start, End int
	Status     string
}

func (r *Register) Calendar(asset string) map[string]Slot {
	slots := make(map[string]Slot)
	for id, b := range r.Bookings {
		if b.Asset == asset && (b.Status == "reserved" || b.Status == "out") {
			slots[id] = b.Slot
		}
	}
	return slots
}

func (r *Register) overlaps(asset, except string, start, end int) bool {
	for id, b := range r.Bookings {
		if b.Asset == asset && id != except && b.Status == "reserved" && start <= b.End && end >= b.Start {
			return true
		}
	}
	return false
}

func (r *Register) valid(start, days int) bool {
	return start >= r.Today && days >= 1 && days <= 365 && start+days-1 <= lastDay
}

type Offer struct {
	Asset                string
	Meter, End, Security int
}

func (r *Register) Find(tariff, site string, start, days int) (Offer, application.Status) {
	rate := r.Rates[tariff]
	if rate == nil {
		return Offer{}, application.Missing
	}
	if !r.valid(start, days) {
		return Offer{}, application.Invalid
	}
	end := start + days - 1
	var best string
	for id, a := range r.Assets {
		if a.Site != site || a.Status != "available" || a.Class != rate.Class || !r.inspected(a, end) || r.overlaps(id, "", start, end) {
			continue
		}
		prev := r.Assets[best]
		if prev == nil || a.Meter < prev.Meter || a.Meter == prev.Meter && (a.Commission < prev.Commission || a.Commission == prev.Commission && id < best) {
			best = id
		}
	}
	if best == "" {
		return Offer{}, "empty"
	}
	return Offer{best, r.Assets[best].Meter, end, days * rate.Daily}, application.OK
}
