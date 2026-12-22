// Package sales owns the transactional sales office and its outbound ports.
package sales

import "network/application"

type Office struct {
	Today        int
	Buyers       map[string]*Buyer
	Rates        map[string]*Rate
	Current      map[string]string
	Tariffs      map[string]*Tariff
	Deals        map[string]*Deal
	Promotions   map[string]*Promotion
	Offers       map[string]*Offer
	Sales        map[string]*Sale
	Invoices     map[string]*Invoice
	Receipts     map[string]*Receipt
	Applications map[string]*Allocation
	Cases        map[string]*Case
	Statements   map[string]*Statement
}

func New() *Office {
	return &Office{
		Today:        1,
		Buyers:       make(map[string]*Buyer),
		Rates:        make(map[string]*Rate),
		Current:      make(map[string]string),
		Tariffs:      make(map[string]*Tariff),
		Deals:        make(map[string]*Deal),
		Promotions:   make(map[string]*Promotion),
		Offers:       make(map[string]*Offer),
		Sales:        make(map[string]*Sale),
		Invoices:     make(map[string]*Invoice),
		Receipts:     make(map[string]*Receipt),
		Applications: make(map[string]*Allocation),
		Cases:        make(map[string]*Case),
		Statements:   make(map[string]*Statement),
	}
}

func (o *Office) Advance(day int) application.Status {
	if day <= o.Today || day > 365000 {
		return "stale"
	}
	o.Today = day
	return application.OK
}
