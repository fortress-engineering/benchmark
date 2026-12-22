package rental

import (
	"fmt"

	"network/wire"
)

type tariff struct {
	Class                    string
	Daily, Allowance, Excess int
}

func (r *registry) addRate(c wire.Command) wire.Result {
	if r.Rates[c.ID] != nil {
		return result("duplicate")
	}
	if r.Classes[c.Ref] == nil {
		return result("missing")
	}
	if c.Amount < 1 || c.Amount > 100000 || c.Units < 0 || c.Units > 10000 || c.Tax < 1 || c.Tax > 10000 {
		return result("invalid")
	}
	r.Rates[c.ID] = &tariff{Class: c.Ref, Daily: c.Amount, Allowance: c.Units, Excess: c.Tax}
	return result("ok")
}

func (r *registry) validPeriod(start, duration int) bool {
	return start >= r.Today && duration >= 1 && duration <= 365 && start+duration-1 <= lastDay
}

func (b *booking) scheduled() bool {
	return b.Status == "reserved" || b.Status == "out"
}

func (r *registry) overlaps(asset string, start, end int, except *booking) bool {
	for _, b := range r.Bookings {
		if b != except && b.Asset == asset && b.scheduled() && start <= b.End && b.Start <= end {
			return true
		}
	}
	return false
}

func (r *registry) calendar(asset string) wire.Result {
	if r.Assets[asset] == nil {
		return result("missing")
	}
	rows := make(map[string]string)
	for id, b := range r.Bookings {
		if b.Asset == asset && b.scheduled() {
			rows[id] = fmt.Sprintf("%d:%d:%s", b.Start, b.End, b.Status)
		}
	}
	return wire.Result{Code: "ok", Rows: rows}
}

func (r *registry) find(c wire.Command) wire.Result {
	rate := r.Rates[c.Ref]
	if rate == nil {
		return result("missing")
	}
	if !r.validPeriod(c.Day, c.Units) {
		return result("invalid")
	}
	end := c.Day + c.Units - 1
	// Collect conflicts once for the entire site search.
	busy := make(map[string]bool)
	for _, b := range r.Bookings {
		if b.scheduled() && c.Day <= b.End && b.Start <= end {
			busy[b.Asset] = true
		}
	}
	var chosen string
	var best *asset
	for id, a := range r.Assets {
		if a.Site != c.Site || a.Class != rate.Class || a.Status != "available" || busy[id] || !r.inspected(a, end) {
			continue
		}
		if best == nil || a.Meter < best.Meter || a.Meter == best.Meter && (a.Commission < best.Commission || a.Commission == best.Commission && id < chosen) {
			chosen, best = id, a
		}
	}
	if best == nil {
		return result("empty")
	}
	return row(c.Ref, chosen, best.Meter, end, c.Units*rate.Daily)
}
