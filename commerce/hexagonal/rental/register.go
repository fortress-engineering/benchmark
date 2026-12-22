// Package rental owns serialized assets, reservations and rental proceeds.
package rental

import "network/application"

type Register struct {
	Today     int
	Classes   map[string]*Class
	Assets    map[string]*Asset
	Capital   map[string]Snapshot
	Rates     map[string]*Rate
	Renters   map[string]*Renter
	Movements map[string]Movement
	Bookings  map[string]*Booking
	Payments  map[string]Payment
	Jobs      map[string]*Job
}

func New() *Register {
	return &Register{
		Today:   1,
		Classes: make(map[string]*Class), Assets: make(map[string]*Asset),
		Capital: make(map[string]Snapshot), Rates: make(map[string]*Rate),
		Renters: make(map[string]*Renter), Movements: make(map[string]Movement),
		Bookings: make(map[string]*Booking), Payments: make(map[string]Payment),
		Jobs: make(map[string]*Job),
	}
}

const lastDay = 365000

func (r *Register) Advance(day int) application.Status {
	if day <= r.Today || day > lastDay {
		return "stale"
	}
	r.Today = day
	return application.OK
}
