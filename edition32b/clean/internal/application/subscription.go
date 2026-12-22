package application

import "network/internal/domain"

type SubscriptionCommand struct {
	Command
	Key string
}

type DeviceRegistry interface {
	Device(serial string) (order, owner string, active bool, fault domain.Fault)
}

type ReceiptFunding interface {
	FundReceipt(invoice string, amount int) domain.Fault
}

type SubscriptionProviders interface {
	Entitlements
	DeviceRegistry
	ReceiptFunding
}

type Subscriptions struct {
	Today       int
	Plans       map[string]*domain.MeteredPlan
	BandPlans   map[string]string
	Contracts   map[string]*domain.Subscription
	Events      map[string]*domain.MeterReading
	Adjustments map[string]domain.MeterCorrection
	Invoices    map[string]*domain.CycleInvoice
	Deposits    map[string]*domain.WalletDeposit
	Payments    map[string]domain.WalletPayment
	Disputes    map[string]*domain.InvoiceDispute
	Reports     map[string]*domain.SubscriptionReport
}

func NewSubscriptions() *Subscriptions {
	return &Subscriptions{
		Today:       1,
		Plans:       make(map[string]*domain.MeteredPlan),
		BandPlans:   make(map[string]string),
		Contracts:   make(map[string]*domain.Subscription),
		Events:      make(map[string]*domain.MeterReading),
		Adjustments: make(map[string]domain.MeterCorrection),
		Invoices:    make(map[string]*domain.CycleInvoice),
		Deposits:    make(map[string]*domain.WalletDeposit),
		Payments:    make(map[string]domain.WalletPayment),
		Disputes:    make(map[string]*domain.InvoiceDispute),
		Reports:     make(map[string]*domain.SubscriptionReport),
	}
}

func (s *Subscriptions) Handle(c SubscriptionCommand, p SubscriptionProviders) Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today || c.Day > domain.LastSubscriptionDay {
			return outcome("stale")
		}
		s.Today = c.Day
		return Result{}
	case "plan", "band", "seal", "withdraw":
		return outcome(s.catalog(c.Command))
	case "apply":
		return outcome(s.apply(c, p))
	case "activate", "renew", "cancel", "change", "stop", "terminate":
		return outcome(s.lifecycle(c.Command, p))
	case "event":
		return outcome(s.event(c.Command))
	case "adjust":
		return outcome(s.adjust(c.Command))
	case "bill":
		return outcome(s.bill(c.ID, c.Ref))
	case "deposit", "pay", "dispute", "resolve":
		return outcome(s.settle(c))
	case "export":
		return outcome(s.export(c.ID, p))
	case "sealbook":
		return outcome(s.sealBook(c.ID, c.Actor))
	default:
		return s.query(c.Command)
	}
}
