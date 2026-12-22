package application

import "network/internal/domain"

type SalesCommand struct {
	Command
	Key string
}

type Sales struct {
	Today       int
	Buyers      map[string]*domain.Buyer
	Rates       map[string]domain.ExchangeRate
	Current     map[string]string
	Tariffs     map[string]*domain.Tariff
	Deals       map[string]*domain.Deal
	Promotions  map[string]*domain.Promotion
	Offers      map[string]*domain.Offer
	Sales       map[string]*domain.Sale
	Invoices    map[string]*domain.Receivable
	Deposits    map[string]*domain.Deposit
	Allocations map[string]*domain.Allocation
	Cases       map[string]*domain.Collection
	Statements  map[string]*domain.BuyerStatement
}

func NewSales() *Sales {
	return &Sales{
		Today:       1,
		Buyers:      make(map[string]*domain.Buyer),
		Rates:       make(map[string]domain.ExchangeRate),
		Current:     make(map[string]string),
		Tariffs:     make(map[string]*domain.Tariff),
		Deals:       make(map[string]*domain.Deal),
		Promotions:  make(map[string]*domain.Promotion),
		Offers:      make(map[string]*domain.Offer),
		Sales:       make(map[string]*domain.Sale),
		Invoices:    make(map[string]*domain.Receivable),
		Deposits:    make(map[string]*domain.Deposit),
		Allocations: make(map[string]*domain.Allocation),
		Cases:       make(map[string]*domain.Collection),
		Statements:  make(map[string]*domain.BuyerStatement),
	}
}

func (s *Sales) Handle(c SalesCommand, peers Distribution) Result {
	switch c.Op {
	case "clock":
		if c.Day <= s.Today || c.Day > 365000 {
			return outcome("stale")
		}
		s.Today = c.Day
		return Result{}
	case "customer", "block", "release", "limit":
		return outcome(s.customer(c.Command))
	case "rate", "tariff", "retire", "deal", "promotion":
		return outcome(s.prices(c.Command))
	case "quote":
		return outcome(s.quote(c))
	case "abandon":
		o := s.Offers[c.ID]
		if o == nil {
			return outcome(missing)
		}
		return outcome(o.Abandon())
	case "sale":
		return outcome(s.commit(c.Command))
	case "allocate", "recall", "cancel", "pick", "ship", "route", "prove", "export":
		return outcome(s.fulfill(c.Command, peers))
	case "bill", "deposit":
		return outcome(s.billing(c.Command))
	case "apply":
		return outcome(s.apply(c))
	case "chase", "review":
		return outcome(s.collectDebt(c.Command))
	case "statement":
		return outcome(s.statement(c.Command))
	default:
		return s.querySales(c.Command)
	}
}
