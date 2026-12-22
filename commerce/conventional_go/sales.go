package main

import "network/wire"

type salesState struct {
	Today        int
	Buyers       map[string]*buyer
	Rates        map[string]exchangeRate
	Current      map[string]string
	Tariffs      map[string]*tariff
	Deals        map[string]*deal
	Promotions   map[string]*promotion
	Offers       map[string]*offer
	Sales        map[string]*sale
	Invoices     map[string]*receivable
	Receipts     map[string]*deposit
	Applications map[string]*application
	Cases        map[string]*collection
	Statements   map[string]*buyerStatement
}

func sales(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := &salesState{
		Today:        1,
		Buyers:       make(map[string]*buyer),
		Rates:        make(map[string]exchangeRate),
		Current:      make(map[string]string),
		Tariffs:      make(map[string]*tariff),
		Deals:        make(map[string]*deal),
		Promotions:   make(map[string]*promotion),
		Offers:       make(map[string]*offer),
		Sales:        make(map[string]*sale),
		Invoices:     make(map[string]*receivable),
		Receipts:     make(map[string]*deposit),
		Applications: make(map[string]*application),
		Cases:        make(map[string]*collection),
		Statements:   make(map[string]*buyerStatement),
	}
	restore(previous, s)
	return commit(previous, s, s.execute(c, call))
}

func (s *salesState) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "clock":
		if c.Day <= s.Today || c.Day > 365000 {
			return result("stale")
		}
		s.Today = c.Day
		return result("ok")
	case "customer", "block", "release", "limit", "account", "age":
		return s.handleBuyer(c)
	case "statement", "history":
		return s.handleStatement(c)
	case "rate":
		return s.setRate(c)
	case "tariff", "retire":
		return s.handleTariff(c)
	case "deal", "quota":
		return s.handleDeal(c)
	case "promotion", "pool":
		return s.handlePromotion(c)
	case "quote":
		return s.quote(c)
	case "abandon", "offer":
		return s.handleOffer(c)
	case "sale":
		return s.confirmSale(c)
	case "allocate", "recall", "cancel", "pick", "ship", "route", "prove", "export", "progress":
		return s.fulfill(c, call)
	case "bill", "receivable":
		return s.handleReceivable(c)
	case "deposit", "receipt":
		return s.handleDeposit(c)
	case "apply", "allocation":
		return s.handleApplication(c)
	case "chase", "review", "collection":
		return s.handleCollection(c)
	default:
		return result("unknown")
	}
}
