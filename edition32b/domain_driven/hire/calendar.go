// Package hire governs dated commitments and the custody cycle of a booking.
package hire

import (
	"network/decision"
	"network/equipment"
)

type Calendar struct {
	Tariffs  map[string]*Tariff
	Bookings map[string]*Booking
}

func New() Calendar { return Calendar{Tariffs: map[string]*Tariff{}, Bookings: map[string]*Booking{}} }

type Period struct{ Start, End int }

func (p Period) Days() int   { return p.End - p.Start + 1 }
func (p Period) valid() bool { return p.Days() >= 1 && p.Days() <= 365 && p.End <= 365000 }

func (b *Booking) active() bool { return b.Status == "reserved" || b.Status == "out" }

func (b *Booking) blocks(p Period) bool {
	return b.active() && b.Start <= p.End && p.Start <= b.End
}

func (c Calendar) Active(asset string) map[string]*Booking {
	bookings := map[string]*Booking{}
	for id, b := range c.Bookings {
		if b.Asset == asset && b.active() {
			bookings[id] = b
		}
	}
	return bookings
}

func (c Calendar) overlaps(asset, except string, p Period) bool {
	for id, b := range c.Bookings {
		if id != except && b.Asset == asset && b.blocks(p) {
			return true
		}
	}
	return false
}

type Offer struct {
	Asset                string
	Meter, End, Security int
}

func (c Calendar) Find(r equipment.Register, tariff, site string, start, days, today int) (Offer, decision.Code) {
	t := c.Tariffs[tariff]
	if t == nil {
		return Offer{}, decision.Missing
	}
	p := Period{start, start + days - 1}
	if start < today || !p.valid() {
		return Offer{}, decision.Invalid
	}
	// Eliminate occupied assets in one pass, regardless of the size of the fleet.
	busy := map[string]bool{}
	for _, b := range c.Bookings {
		if b.blocks(p) {
			busy[b.Asset] = true
		}
	}
	best := ""
	for id, a := range r.Assets {
		if a.Site != site || a.Status != "available" || a.Class != t.Class || busy[id] || !r.ClearedThrough(a, p.End) {
			continue
		}
		prior := r.Assets[best]
		if prior == nil || a.Meter < prior.Meter || a.Meter == prior.Meter && (a.Commission < prior.Commission || a.Commission == prior.Commission && id < best) {
			best = id
		}
	}
	if best == "" {
		return Offer{}, "empty"
	}
	return Offer{Asset: best, Meter: r.Assets[best].Meter, End: p.End, Security: days * t.Daily}, decision.OK
}
