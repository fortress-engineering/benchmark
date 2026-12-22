package usecase

import (
	"maps"
	"orders/internal/entity"
	"slices"
)

type Book struct {
	Exchanges        entity.ExchangeLog
	Day              int
	Audience         map[string]bool
	Outbox           map[string]entity.Delivery
	Prices, Receipts map[string]int
	Accounts         map[string]bool
	Sales            map[string]entity.Sale
	Audit            []Event
}
type Gateway interface {
	Load() Book
	Save(Book)
}
type Output interface{ Present(string, State) error }
type Interactor struct{ Gateway Gateway }

func (i Interactor) Execute(c Command, out Output) error {
	b := i.Gateway.Load()
	code := b.process(c)
	if code == "ok" && c.Op != "report" {
		i.Gateway.Save(b)
	}
	return out.Present(code, b.project())
}
func (b Book) project() State {
	s := Empty()
	s.Warranties = b.Exchanges.Snapshot()
	s.Day = b.Day
	s.Subscriptions = maps.Clone(b.Audience)
	s.Deadlines = map[string]int{}
	s.Holds = map[string]bool{}
	s.Notices = map[string]Notice{}
	for id, d := range b.Outbox {
		s.Notices[id] = Notice{d.Recipient, d.Tries, d.Status()}
	}
	s.Customers = maps.Clone(b.Accounts)
	s.History = slices.Clone(b.Audit)
	for key, price := range b.Prices {
		s.Products[key] = Product{price, b.Receipts[key]}
	}
	for key, v := range b.Sales {
		if v.Held {
			s.Holds[key] = true
		}
		if v.Due > 0 {
			s.Deadlines[key] = v.Due
		}
		s.Orders[key] = Order{v.Buyer, v.Item, v.Quantity, v.Charge, v.Phase}
		p := s.Products[v.Item]
		p.Stock -= v.Committed()
		s.Products[v.Item] = p
		s.Revenue += v.Captured()
	}
	return s
}
func (b *Book) process(c Command) string {
	switch c.Op {
	case "warrant", "validate", "replace", "withdraw":
		return b.exchange(c)
	case "subscribe", "deliver", "retry":
		return b.communicate(c)
	case "advance":
		return b.expire(c.Day)
	case "schedule", "amend", "hold", "release":
		return b.revise(c)
	case "report":
		return "ok"
	case "account":
		if c.Customer == "" {
			return "invalid"
		}
		b.Accounts[c.Customer] = c.Active
	case "list":
		if c.Price < 1 || c.Price > 1000000 || c.SKU == "" {
			return "invalid"
		}
		b.Prices[c.SKU] = c.Price
	case "restock":
		if _, ok := b.Prices[c.SKU]; !ok {
			return "unknown_product"
		}
		if c.Units < 1 || c.Units > 1000000-b.Receipts[c.SKU] {
			return "invalid"
		}
		b.Receipts[c.SKU] += c.Units
	case "place":
		return b.checkout(c)
	case "pay", "ship", "cancel", "return":
		sale, ok := b.Sales[c.ID]
		if !ok {
			return "unknown_order"
		}
		old := sale.Captured()
		if code := sale.Change(c.Op, c.Declined); code != "ok" {
			return code
		}
		if c.Op == "ship" && b.Audience[sale.Buyer] {
			b.Outbox[c.ID] = entity.Delivery{Recipient: sale.Buyer}
		}
		b.Sales[c.ID] = sale
		b.Audit = append(b.Audit, Event{c.ID, c.Op, sale.Captured() - old})
	default:
		return "unknown_operation"
	}
	return "ok"
}
func (b *Book) checkout(c Command) string {
	if c.Units <= 0 || c.Units > 10000 || c.ID == "" {
		return "invalid"
	}
	if _, ok := b.Sales[c.ID]; ok {
		return "duplicate"
	}
	if !b.Accounts[c.Customer] {
		return "inactive"
	}
	price, ok := b.Prices[c.SKU]
	if !ok {
		return "unknown_product"
	}
	if b.project().Products[c.SKU].Stock < c.Units {
		return "shortage"
	}
	b.Sales[c.ID] = entity.Reserve(c.Customer, c.SKU, c.Units, price)
	b.Audit = append(b.Audit, Event{c.ID, "place", 0})
	return "ok"
}
