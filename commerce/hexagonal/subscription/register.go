// Package subscription owns metered contracts, invoices and their settlement.
package subscription

import "network/application"

type Register struct {
	Today       int
	Plans       map[string]*Tariff
	Bands       map[string]Band
	Contracts   map[string]*Contract
	Events      map[string]*Reading
	Corrections map[string]Correction
	Invoices    map[string]*Invoice
	Deposits    map[string]*Deposit
	Allocations map[string]Allocation
	Disputes    map[string]*Decision
	Reports     map[string]Report
}

func New() *Register {
	return &Register{
		Today:       1,
		Plans:       make(map[string]*Tariff),
		Bands:       make(map[string]Band),
		Contracts:   make(map[string]*Contract),
		Events:      make(map[string]*Reading),
		Corrections: make(map[string]Correction),
		Invoices:    make(map[string]*Invoice),
		Deposits:    make(map[string]*Deposit),
		Allocations: make(map[string]Allocation),
		Disputes:    make(map[string]*Decision),
		Reports:     make(map[string]Report),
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
