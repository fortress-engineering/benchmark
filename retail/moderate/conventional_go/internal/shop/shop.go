// Package shop owns the order lifecycle. Prices are integer cents.
package shop

import "orders/internal/trade"
import "orders/internal/forms"

type Product struct {
	Price int
	Stock int
}
type Order struct {
	Customer string
	SKU      string
	Units    int
	Total    int
	Status   string
}
type Event struct {
	ID     string
	Action string
	Amount int
}
type Store struct {
	Products  map[string]Product
	Customers map[string]bool
	Orders    map[string]Order
	History   []Event
	Revenue   int
	Operations
}
type Command struct {
	Work                                  trade.Input
	Language                              string
	PO, Supplier, Lot, Bill               string
	Amount                                int
	Case, Actor, Role, Currency           string
	Points                                int
	Country, Region, Book, Locale, Parcel string
	Day                                   int
	Failed                                bool
	Op                                    string
	ID                                    string
	Customer                              string
	SKU                                   string
	Units                                 int
	Price                                 int
	Active                                bool
	Declined                              bool
}

func New() *Store {
	return &Store{Products: map[string]Product{}, Customers: map[string]bool{}, Orders: map[string]Order{}, History: []Event{}, Operations: Operations{Deadlines: map[string]int{}, Holds: map[string]bool{}, Subscriptions: map[string]bool{}, Notices: map[string]Notice{}}}
}

// Apply executes one command at a time. Rejections never change the store.
func (s *Store) Apply(c Command) string {
	switch c.Op {
	case "grant", "delegate", "rescind":
		return s.access(c.Op, c.Work)
	case "vendor", "blacklist":
		return s.supplier(c.Op, c.Work)
	case "source":
		return s.source(c.Work)
	case "award", "abandon", "tender", "unload", "reconcile":
		return s.contract(c.Op, c.Work)
	case "component", "removecomponent":
		return s.parts(c.Op, c.Work)
	case "plan":
		return s.plan(c.Work)
	case "abortjob", "startjob", "complete":
		return s.job(c.Op, c.Work)
	case "tracebatch":
		return s.trace(c.Work)
	case "batch", "attach", "detach", "certify":
		return s.batch(c.Op, c.Work)
	case "enqueue":
		return s.queue(c.Work)
	case "lease", "ack", "nack", "reap", "replay":
		return s.transport(c.Op, c.Work)
	case "audit":
		return s.audit(c.Work)
	case "depot", "pause", "inbound", "count", "isolate":
		return s.warehouse(c.Op, c.Work)
	case "move", "arrive", "divert":
		return s.transfer(c.Op, c.Work)
	case "pick", "dispatch", "releasepick":
		return s.picking(c.Op, c.Work)
	case "rma", "receiveback", "dispose":
		return s.returnParts(c.Op, c.Work)
	case "recall":
		return s.recall(c.Work)
	case "policy", "forecast":
		return s.replenish(c.Op, c.Work)
	case "terms", "suspend", "rate":
		return s.terms(c.Op, c.Work)
	case "offer", "revoke", "bill":
		return s.offer(c.Op, c.Work)
	case "deposit", "statement", "closebooks":
		return s.bank(c.Op, c.Work)
	case "match", "unmatch":
		return s.allocate(c.Op, c.Work)
	case "dispute", "chase", "forgive":
		return s.collect(c.Op, c.Work)
	case "warrant", "validate", "replace", "withdraw":
		return s.warranty(c.Op, c.Work)
	case "route", "pack", "unpack":
		return s.manifest(c)
	case "purchase", "authorize", "void", "receive", "grade", "invoice", "settle":
		return s.purchase(c)
	case "budget", "countersign", "interpret", "inspect", "recover":
		return s.network(c)
	case "claim", "approve", "deny", "redeem":
		return s.service(c)
	case "advance", "schedule", "amend", "hold", "release":
		return s.fulfill(c)
	case "subscribe", "deliver", "retry":
		return s.notify(c)
	case "report":
		return "ok"
	case "account":
		if c.Customer == "" {
			return "invalid"
		}
		s.Customers[c.Customer] = c.Active
	case "list":
		if c.SKU == "" || c.Price < 1 || c.Price > 1000000 {
			return "invalid"
		}
		p := s.Products[c.SKU]
		p.Price = c.Price
		s.Products[c.SKU] = p
	case "restock":
		p, found := s.Products[c.SKU]
		if !found {
			return "unknown_product"
		}
		// Outstanding orders can still be cancelled or returned.
		received := p.Stock
		for _, order := range s.Orders {
			if order.SKU == c.SKU && order.Status != "cancelled" && order.Status != "returned" {
				received += order.Units
			}
		}
		if c.Units < 1 || c.Units > 1000000-received {
			return "invalid"
		}
		p.Stock += c.Units
		s.Products[c.SKU] = p
	case "place":
		if c.ID == "" || c.Units < 1 || c.Units > 10000 {
			return "invalid"
		}
		if _, found := s.Orders[c.ID]; found {
			return "duplicate"
		}
		if !s.Customers[c.Customer] {
			return "inactive"
		}
		p, found := s.Products[c.SKU]
		if !found {
			return "unknown_product"
		}
		if p.Stock < c.Units {
			return "shortage"
		}
		total := quote(p.Price, c.Units)
		p.Stock -= c.Units
		s.Products[c.SKU] = p
		s.Orders[c.ID] = Order{c.Customer, c.SKU, c.Units, total, "reserved"}
		s.History = append(s.History, Event{c.ID, c.Op, 0})
	case "pay", "ship", "cancel", "return":
		return s.transition(c)
	default:
		return "unknown_operation"
	}
	return "ok"
}

func (s *Store) transition(c Command) string {
	o, found := s.Orders[c.ID]
	if !found {
		return "unknown_order"
	}
	delta := 0
	switch c.Op {
	case "pay":
		if o.Status != "reserved" {
			return "conflict"
		}
		if c.Declined {
			return "declined"
		}
		o.Status = "paid"
		delta = o.Total
	case "ship":
		if o.Status != "paid" {
			return "conflict"
		}
		if s.Holds[c.ID] {
			return "held"
		}
		if _, ok := s.Routes[c.ID]; ok && s.packed(c.ID) != o.Units {
			return "incomplete"
		}
		o.Status = "shipped"
		if s.Subscriptions[o.Customer] {
			s.Notices[c.ID] = Notice{Customer: o.Customer, Status: "pending"}
		}
	case "cancel", "return":
		if c.Op == "return" {
			if o.Status != "shipped" {
				return "conflict"
			}
			o.Status = "returned"
		} else {
			if o.Status != "paid" && o.Status != "reserved" {
				return "conflict"
			}
			o.Status = "cancelled"
		}
		if s.Orders[c.ID].Status != "reserved" {
			delta = -o.Total
		}
		p := s.Products[o.SKU]
		p.Stock += o.Units
		s.Products[o.SKU] = p
	}
	delete(s.Deadlines, c.ID)
	delete(s.Holds, c.ID)
	s.Revenue += delta
	s.Orders[c.ID] = o
	s.History = append(s.History, Event{c.ID, c.Op, delta})
	return "ok"
}

type Notice struct {
	Customer string
	Attempts int
	Status   string
}

type Operations struct {
	trade.Service
	trade.Finance
	trade.Logistics
	trade.Enterprise
	forms.Network
	forms.Supply
	forms.Support
	forms.Dispatch
	Day           int               `json:",omitempty"`
	Deadlines     map[string]int    `json:",omitempty"`
	Holds         map[string]bool   `json:",omitempty"`
	Subscriptions map[string]bool   `json:",omitempty"`
	Notices       map[string]Notice `json:",omitempty"`
}
