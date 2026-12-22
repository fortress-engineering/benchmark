package usecase

import (
	"maps"
	"orders/internal/entity"
	"slices"
)

type Book struct {
	Office           entity.Office
	Spares           entity.Inventory
	Billing          entity.Ledger
	Exchanges        entity.ExchangeLog
	Inbound          entity.Inbound
	Network          entity.Network
	Awards           entity.Fund
	Manifest         entity.Manifest
	Day              int
	Audience         map[string]bool
	Outbox           map[string]entity.Delivery
	Prices, Receipts map[string]int
	Accounts         map[string]bool
	Sales            map[string]entity.Sale
	Audit            []Event
}
type Gateway interface {
	Directory
	Load() Book
	Save(Book)
}
type Output interface{ Present(string, State) error }
type Interactor struct{ Gateway Gateway }

func (i Interactor) Execute(c Command, out Output) error {
	b := i.Gateway.Load()
	code := i.handle(&b, c)
	if code == "ok" && c.Op != "report" {
		i.Gateway.Save(b)
	}
	return out.Present(code, b.project())
}
func (b Book) project() State {
	s := Empty()
	s.Dispatch = b.Manifest.View()
	s.Claims = b.Awards.Records()
	s.Network = b.Network.View()
	s.Supply = b.Inbound.View()
	s.Warranties = b.Exchanges.Snapshot()
	s.Finance = b.Billing.View()
	s.Logistics = b.Spares.View()
	s.Enterprise = b.Office.View()
	s.detach()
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

// Presenters may retain the response. Detach shared record collections
// and their nested lines before handing control to an outer adapter.
func (s *State) detach() {
	s.Purchases = maps.Clone(s.Purchases)
	s.Lots = maps.Clone(s.Lots)
	s.Claims = maps.Clone(s.Claims)
	s.Budgets = maps.Clone(s.Budgets)
	s.Languages = maps.Clone(s.Languages)
	s.Inspections = maps.Clone(s.Inspections)
	s.Routes = maps.Clone(s.Routes)
	s.Parcels = maps.Clone(s.Parcels)

	s.Terms = maps.Clone(s.Terms)
	s.Rates = maps.Clone(s.Rates)
	s.Offers = maps.Clone(s.Offers)
	s.Invoices = maps.Clone(s.Invoices)
	s.Receipts = maps.Clone(s.Receipts)
	s.Allocations = maps.Clone(s.Allocations)
	s.Statements = maps.Clone(s.Statements)
	s.Journal = slices.Clone(s.Journal)

	s.Depots = maps.Clone(s.Depots)
	s.Bins = maps.Clone(s.Bins)
	s.Counts = slices.Clone(s.Counts)
	s.Moves = maps.Clone(s.Moves)
	s.RMAs = maps.Clone(s.RMAs)
	s.Policies = maps.Clone(s.Policies)
	s.Forecasts = maps.Clone(s.Forecasts)
	s.Picks = maps.Clone(s.Picks)
	for id, pick := range s.Picks {
		pick.Lines = slices.Clone(pick.Lines)
		s.Picks[id] = pick
	}
	s.Recalls = maps.Clone(s.Recalls)
	for id, r := range s.Recalls {
		r.Picks = slices.Clone(r.Picks)
		s.Recalls[id] = r
	}

	s.Grants = maps.Clone(s.Grants)
	s.Vendors = maps.Clone(s.Vendors)
	s.Contracts = maps.Clone(s.Contracts)
	s.Parts = maps.Clone(s.Parts)
	s.Messages = maps.Clone(s.Messages)
	s.Snapshots = maps.Clone(s.Snapshots)
	s.Jobs = maps.Clone(s.Jobs)
	for id, j := range s.Jobs {
		j.Lines = slices.Clone(j.Lines)
		s.Jobs[id] = j
	}
	s.Traces = maps.Clone(s.Traces)
	for id, t := range s.Traces {
		t.Bins = slices.Clone(t.Bins)
		t.Picks = slices.Clone(t.Picks)
		s.Traces[id] = t
	}
	s.Batches = maps.Clone(s.Batches)
	for id, b := range s.Batches {
		b.Refs = slices.Clone(b.Refs)
		s.Batches[id] = b
	}
}
func (b *Book) process(c Command) string {
	switch c.Op {
	case "grant", "delegate", "rescind", "vendor", "blacklist":
		return b.administration(c)
	case "source", "award", "tender", "abandon", "unload", "reconcile":
		return b.sourcing(c)
	case "component", "removecomponent", "plan", "startjob", "abortjob", "complete", "tracebatch":
		return b.fabrication(c)
	case "batch", "attach", "detach", "certify", "enqueue", "lease", "ack", "nack", "reap", "replay", "audit":
		return b.treasury(c)
	case "depot", "pause", "inbound", "isolate", "count", "move", "arrive", "divert",
		"pick", "releasepick", "dispatch", "rma", "receiveback", "dispose", "recall", "policy", "forecast":
		return b.logistics(c)
	case "terms", "suspend", "rate", "offer", "revoke", "bill", "deposit",
		"match", "unmatch", "dispute", "chase", "forgive", "statement", "closebooks":
		return b.billing(c)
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
		if c.Op == "ship" && sale.Phase == "paid" && !sale.Held && !b.Manifest.Ready(c.ID, sale.Quantity) {
			return "incomplete"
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
