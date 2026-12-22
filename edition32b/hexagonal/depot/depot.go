// Package depot owns repair decisions within one locked service transaction.
package depot

import "network/application"

type Depot struct {
	Today    int
	Policies map[string]*Policy
	Devices  map[string]*Device
	Recalls  map[string]*Recall
	Tickets  map[string]*Ticket
	Parts    map[string]*Part
	Shifts   map[string]*Shift
	Payments map[string]Payment
	Claims   map[string]*Claim
	Reports  map[string]Report
}

func New() *Depot {
	return &Depot{
		Today:    1,
		Policies: make(map[string]*Policy),
		Devices:  make(map[string]*Device),
		Recalls:  make(map[string]*Recall),
		Tickets:  make(map[string]*Ticket),
		Parts:    make(map[string]*Part),
		Shifts:   make(map[string]*Shift),
		Payments: make(map[string]Payment),
		Claims:   make(map[string]*Claim),
		Reports:  make(map[string]Report),
	}
}

const lastDay = 365000

func positive(n int) bool { return n > 0 && n <= 1_000_000 }

func (d *Depot) Advance(day int) application.Status {
	if day <= d.Today {
		return "stale"
	}
	if day > lastDay {
		return application.Invalid
	}
	d.Today = day
	return application.OK
}
