package commerce

import (
	"orders/internal/care"
	"orders/internal/dispatch"
	"orders/internal/notifications"
	"orders/internal/procurement"
	"orders/internal/receivables"
	"orders/internal/returns"
	"orders/internal/sales"
	"orders/internal/spares"
	"orders/internal/warehouse"
	"orders/internal/warranty"
)

type Desk struct {
	*enterprise
	spares    *spares.Network
	books     *receivables.Book
	exchanges *warranty.Register
	purchases *procurement.Office
	returns   returns.Ledger
	care      *care.Register
	shipping  *dispatch.Registry
	day       int
	outbox    notifications.Outbox
	members   map[string]bool
	stock     map[string]*warehouse.Item
	sales     map[string]*sales.Order
	journal   []Event
}

func Open() *Desk {
	network := spares.Open()
	return &Desk{newEnterprise(network), network, receivables.Open(), warranty.Open(), procurement.Open(), returns.Ledger{}, care.New(), dispatch.Open(), 0, notifications.New(), map[string]bool{}, map[string]*warehouse.Item{}, map[string]*sales.Order{}, []Event{}}
}

type Response struct {
	Code  string
	State State
}

func (d *Desk) Receive(c Command) Response {
	code := d.execute(c)
	state := Empty()
	state.Dispatch = d.shipping.Snapshot()
	state.Claims = d.care.Report()
	state.Inspections = d.returns.View()
	state.Budgets = d.care.Budgets()
	state.Languages = d.care.Interpreters()
	state.Supply = d.purchases.Snapshot()
	state.Service = d.exchangeReport()
	state.Finance = d.financialReport()
	state.Logistics = d.sparesReport()
	state.Enterprise = d.enterpriseReport()
	state.Day = d.day
	state.Deadlines = map[string]int{}
	state.Holds = map[string]bool{}
	state.Subscriptions = d.outbox.Subscribed
	state.Notices = map[string]Notice{}
	for id, n := range d.outbox.Queue {
		state.Notices[id] = Notice{n.Customer, n.Attempts, n.Status}
	}
	state.History = d.journal
	for _, event := range d.journal {
		state.Revenue += event.Amount
	}
	for customer, active := range d.members {
		state.Customers[customer] = active
	}
	for sku, item := range d.stock {
		state.Products[sku] = Product{item.Price(), item.Available()}
	}
	for id, o := range d.sales {
		if o.Due() > 0 {
			state.Deadlines[id] = o.Due()
		}
		if o.Held() {
			state.Holds[id] = true
		}
		state.Orders[id] = Order{o.Buyer(), o.Item(), o.Quantity(), int(o.Amount()), o.Stage()}
	}
	return Response{code, state}
}
func (d *Desk) execute(c Command) string {
	item := d.stock[c.SKU]
	switch c.Op {
	case "grant", "delegate", "rescind":
		return d.authority(c)
	case "vendor", "blacklist", "source", "award", "tender", "abandon", "unload", "reconcile":
		return d.sourcing(c)
	case "component", "removecomponent", "plan", "startjob", "abortjob", "complete", "tracebatch":
		return d.fabricate(c)
	case "batch", "attach", "detach", "certify", "enqueue", "lease", "ack", "nack", "reap", "replay", "audit":
		return d.treasury(c)
	case "depot", "pause", "inbound", "isolate", "count", "move", "arrive", "divert",
		"pick", "releasepick", "dispatch", "rma", "receiveback", "dispose", "recall", "policy", "forecast":
		return d.logistics(c)
	case "terms", "suspend", "rate", "offer", "revoke", "bill", "deposit",
		"match", "unmatch", "dispute", "chase", "forgive", "statement", "closebooks":
		return d.billing(c)
	case "warrant", "validate", "withdraw", "replace":
		return d.exchange(c)
	case "purchase", "authorize", "void", "receive", "grade", "invoice", "settle":
		return d.procure(c)
	case "budget", "countersign", "interpret", "inspect", "recover":
		return d.assure(c)
	case "claim", "approve", "deny", "redeem":
		return d.support(c)
	case "route", "pack", "unpack":
		return d.prepare(c)
	case "schedule", "amend", "hold", "release":
		return d.revise(c)
	case "advance":
		return d.advance(c.Day)
	case "subscribe":
		if _, ok := d.members[c.Customer]; !ok {
			return "unknown_customer"
		}
		d.outbox.Subscribe(c.Customer, c.Active)
	case "deliver", "retry":
		return d.outbox.Attempt(c.ID, c.Op == "retry", c.Failed)
	case "account":
		if c.Customer == "" {
			return "invalid"
		}
		d.members[c.Customer] = c.Active
	case "list":
		if c.SKU == "" {
			return "invalid"
		}
		if item == nil {
			item = &warehouse.Item{}
		}
		if result := item.Reprice(c.Price); result != "ok" {
			return result
		}
		d.stock[c.SKU] = item
	case "restock":
		if item == nil {
			return "unknown_product"
		}
		return item.Receive(c.Units)
	case "place":
		if c.ID == "" || c.Units <= 0 || c.Units > 10000 {
			return "invalid"
		}
		if d.sales[c.ID] != nil {
			return "duplicate"
		}
		if !d.members[c.Customer] {
			return "inactive"
		}
		if item == nil {
			return "unknown_product"
		}
		if !item.Hold(c.Units) {
			return "shortage"
		}
		d.sales[c.ID] = sales.Reserve(c.Customer, c.SKU, c.Units, item.Price())
		d.journal = append(d.journal, Event{c.ID, c.Op, 0})
	case "pay", "cancel", "return", "ship":
		order := d.sales[c.ID]
		if order == nil {
			return "unknown_order"
		}
		if c.Op == "ship" && order.Stage() == "paid" && !order.Held() && !d.shipping.Complete(c.ID) {
			return "incomplete"
		}
		event, code := order.Apply(c.Op, c.Declined)
		if code != "ok" {
			return code
		}
		if event.Action == "ship" {
			d.outbox.Shipped(c.ID, order.Buyer())
		}
		if event.Released > 0 {
			d.stock[order.Item()].Release(event.Released)
		}
		d.journal = append(d.journal, Event{c.ID, event.Action, int(event.Payment)})
	case "report":
	default:
		return "unknown_operation"
	}
	return "ok"
}
