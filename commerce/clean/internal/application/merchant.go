package application

import (
	"network/internal/domain"
	"strconv"
)

type Merchant struct {
	Orders     map[string]*domain.Order
	Returns    map[string]*domain.Return
	Shipments  map[string]*domain.Shipment
	LabelFor   map[string]string
	Ledger     domain.Ledger
	Deposits   map[string]bool
	Transfers  map[string]*domain.Transfer
	Lines      map[string]*domain.Line
	LineFor    map[string]string
	Books      map[int]domain.Book
	Amendments map[string]domain.Amendment
}

func NewMerchant() *Merchant {
	return &Merchant{
		Orders: make(map[string]*domain.Order), Returns: make(map[string]*domain.Return),
		Shipments: make(map[string]*domain.Shipment), LabelFor: make(map[string]string),
		Ledger: domain.Ledger{Period: 1}, Deposits: make(map[string]bool),
		Transfers: make(map[string]*domain.Transfer), Lines: make(map[string]*domain.Line),
		LineFor: make(map[string]string), Books: make(map[int]domain.Book),
		Amendments: make(map[string]domain.Amendment),
	}
}

func (m *Merchant) Handle(c Command, peers Providers) Result {
	switch c.Op {
	case "entitlement":
		return read(c.ID, m.Orders[c.ID])
	case "return":
		return read(c.ID, m.Returns[c.ID])
	case "shipment":
		return read(c.ID, m.Shipments[c.ID])
	case "payment":
		return read(c.ID, m.Transfers[c.ID])
	case "balance":
		return read("cash", &m.Ledger)
	case "line":
		return read(c.ID, m.Lines[c.ID])
	case "amendment":
		a, ok := m.Amendments[c.ID]
		if !ok {
			return outcome(missing)
		}
		return read(c.ID, &a)
	case "book":
		b, ok := m.Books[c.Day]
		if !ok {
			return outcome(missing)
		}
		return read(strconv.Itoa(c.Day), &b)
	case "order", "request", "collect", "confirm":
		return outcome(m.returns(c, peers.Receiving))
	case "label", "tender", "track":
		return outcome(m.shipping(c, peers.Shipping))
	case "fund", "payout", "refund", "void", "authorize", "send", "reconcile", "reverse":
		return outcome(m.finance(c, peers.Clearing))
	case "statement", "match", "correct", "close", "amend":
		return outcome(m.report(c))
	default:
		return outcome(unknown)
	}
}
