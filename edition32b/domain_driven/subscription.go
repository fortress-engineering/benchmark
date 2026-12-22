package main

import (
	"network/billing"
	"network/decision"
	"network/metering"
	"network/wire"
	"strconv"
	"strings"
)

func init() { wire.Register("subscription", subscription) }

type subscriptions struct {
	Today    int
	Register metering.Register
	Accounts billing.Accounts
}

func subscription(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := subscriptions{Today: 1, Register: metering.New(), Accounts: billing.New()}
	restore(previous, &s)
	if r, ok := s.read(c); ok {
		return previous, r
	}
	d := s.execute(c, subscriptionGateway{gateway{call}})
	return commit(previous, &s, answer(d))
}

func (s *subscriptions) execute(c wire.Command, peer subscriptionGateway) decision.Code {
	id, ref, actor, today := c.ID, c.Ref, c.Actor, s.Today
	r, a := s.Register, s.Accounts
	switch c.Op {
	case "advance":
		if c.Day <= today || c.Day > 365000 {
			return "stale"
		}
		s.Today = c.Day
		return decision.OK
	case "plan":
		return r.Catalog.Plan(id, c.SKU, c.Day, c.Amount, c.Units, c.Tax)
	case "band":
		return r.Catalog.Band(id, ref, c.Units, c.Amount)
	case "seal":
		return r.Catalog.Plans[id].Seal()
	case "withdraw":
		return r.Catalog.Plans[id].Withdraw()
	case "apply":
		return r.Apply(id, ref, c.Key, actor, peer)
	case "activate":
		return r.Activate(id, today, peer)
	case "cancel":
		return r.Contracts[id].Cancel(actor)
	case "change":
		return r.Change(id, ref, actor)
	case "stop":
		return r.Contracts[id].StopRenewals(actor)
	case "event":
		return r.Event(id, ref, c.Day, c.Units, today)
	case "adjust":
		return r.Adjust(id, ref, actor, c.Units)
	case "bill":
		if a.Invoices[id] != nil {
			return decision.Duplicate
		}
		statement, d := r.Bill(ref, id, today)
		if d != decision.OK {
			return d
		}
		a.Issue(id, statement, today)
		return decision.OK
	case "renew":
		return r.Renew(id, today, a, peer)
	case "terminate":
		return r.Contracts[id].Terminate()
	case "deposit":
		return a.Deposit(id, actor, c.Amount)
	case "pay":
		return a.Pay(id, ref, c.Key, c.Amount)
	case "dispute":
		return a.Dispute(id, ref, actor, c.Amount, today)
	case "resolve":
		return a.Resolve(id, actor, c.Amount)
	case "export":
		return a.Invoices[id].Export(id, peer)
	case "sealbook":
		return a.SealBook(id, actor, today)
	}
	return decision.Unknown
}

type subscriptionGateway struct{ gateway }

func (g subscriptionGateway) Device(serial string) (metering.Device, decision.Code) {
	rows, d := g.contact("service", wire.Command{Op: "device", ID: serial, Version: 2})
	if d != decision.OK {
		return metering.Device{}, d
	}
	f := strings.Split(rows[serial], ":")
	if len(f) != 9 {
		return metering.Device{}, decision.Disputed
	}
	return metering.Device{Order: f[0], Owner: f[2], Active: f[5] == "active"}, decision.OK
}

func (g subscriptionGateway) Entitlement(order string) (string, int, decision.Code) {
	rows, d := g.contact("merchant", wire.Command{Op: "entitlement", ID: order, Version: 2})
	if d != decision.OK {
		return "", 0, d
	}
	f := strings.Split(rows[order], ":")
	if len(f) != 5 {
		return "", 0, decision.Disputed
	}
	remaining, err := strconv.Atoi(f[2])
	if err != nil {
		return "", 0, decision.Disputed
	}
	return f[0], remaining, decision.OK
}

func (g subscriptionGateway) Fund(invoice string, amount int) decision.Code {
	_, d := g.contact("merchant", wire.Command{Op: "fund", ID: "U~" + invoice, Amount: amount})
	// The protected invoice key can only have been used for this settlement.
	if d == decision.Duplicate {
		return decision.OK
	}
	return d
}
