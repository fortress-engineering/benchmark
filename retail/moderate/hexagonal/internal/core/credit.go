package core

import "orders/internal/trade"

type Credit interface {
	SaveTerms(customer string, terms trade.Terms)
	SaveRate(currency string, rate int)
	SaveOffer(key string, offer trade.Offer)
}

func configureCredit(out Credit, op string, w trade.Input, d State) string {
	terms, found := d.Terms[w.Customer]
	switch op {
	case "terms":
		if !d.Customers[w.Customer] {
			return "inactive"
		}
		if w.Currency != "USD" && w.Currency != "EUR" && w.Currency != "GBP" {
			return "invalid"
		}
		if w.Limit < 1 || w.Limit > 1_000_000_000 || w.Day < 1 || w.Day > 90 || w.Rate < 0 || w.Rate > 2500 {
			return "invalid"
		}
		if found && terms.Currency != w.Currency {
			return "conflict"
		}
		if open, _ := exposure(d, w.Customer); w.Limit < open {
			return "capacity"
		}
		terms.Currency, terms.Limit = w.Currency, w.Limit
		terms.Days, terms.TaxRate = w.Day, w.Rate
		out.SaveTerms(w.Customer, terms)
	case "suspend":
		if !found {
			return "missing"
		}
		if terms.Frozen == w.Active {
			return "conflict"
		}
		terms.Frozen = w.Active
		out.SaveTerms(w.Customer, terms)
	case "rate":
		if (w.Currency != "EUR" && w.Currency != "GBP") || w.Rate < 1 || w.Rate > 1000 {
			return "invalid"
		}
		out.SaveRate(w.Currency, w.Rate)
	case "offer":
		if !found {
			return "missing"
		}
		return quoteService(out, w, d, terms)
	case "revoke":
		offer, ok := d.Offers[w.Key]
		if !ok {
			return "missing"
		}
		if offer.Status != "quoted" {
			return "conflict"
		}
		offer.Status = "revoked"
		out.SaveOffer(w.Key, offer)
	}
	return "ok"
}

func exposure(d State, customer string) (open int, overdue bool) {
	for _, inv := range d.Invoices {
		if inv.Customer == customer && inv.Open > 0 {
			open += inv.Open
			overdue = overdue || inv.Due < d.Day
		}
	}
	return
}

func spotRate(d State, currency string) int {
	if currency == "USD" {
		return 100
	}
	return d.Rates[currency]
}

func basisPoints(amount, rate int) int {
	return (amount*rate + 5000) / 10000
}

func quoteService(out Credit, w trade.Input, d State, terms trade.Terms) string {
	order, exists := d.Orders[w.ID]
	if !exists {
		return "missing"
	}
	if order.Customer != w.Customer || order.Status != "shipped" {
		return "conflict"
	}
	if w.Key == "" {
		return "invalid"
	}
	if _, used := d.Offers[w.Key]; used {
		return "duplicate"
	}
	if w.Amount < 1 || w.Amount > 1_000_000 || w.Day < d.Day || w.Day > 365000 || w.Rate < 0 || w.Rate > 5000 {
		return "invalid"
	}
	rate := spotRate(d, terms.Currency)
	if rate == 0 {
		return "missing"
	}
	net := w.Amount - basisPoints(w.Amount, w.Rate)
	out.SaveOffer(w.Key, trade.Offer{
		Customer: w.Customer, Order: w.ID, Status: "quoted", Until: w.Day, Rate: rate,
		Net: net, Tax: basisPoints(net, terms.TaxRate),
	})
	return "ok"
}
