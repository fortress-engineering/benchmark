// Package supply owns procurement decisions and their durable records.
// All mutations of an Office belong to one purchasing transaction.
package supply

import "network/application"

type Office struct {
	Today        int
	Vendors      map[string]*Vendor
	Agreements   map[string]*Agreement
	Plans        map[string]*Plan
	Tenders      map[string]*Tender
	Quotes       map[string]*Quote
	Purchases    map[string]*Purchase
	Appointments map[string]*Appointment
	Consignments map[string]*Consignment
	Invoices     map[string]*Invoice
}

func New() *Office {
	return &Office{
		Today:        1,
		Vendors:      make(map[string]*Vendor),
		Agreements:   make(map[string]*Agreement),
		Plans:        make(map[string]*Plan),
		Tenders:      make(map[string]*Tender),
		Quotes:       make(map[string]*Quote),
		Purchases:    make(map[string]*Purchase),
		Appointments: make(map[string]*Appointment),
		Consignments: make(map[string]*Consignment),
		Invoices:     make(map[string]*Invoice),
	}
}

func (o *Office) Advance(day int) application.Status {
	if day <= o.Today || day > 365000 {
		return "stale"
	}
	o.Today = day
	return application.OK
}
