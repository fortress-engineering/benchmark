// Package subscription manages metered contracts and customer receipts.
package subscription

import (
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

const lastDay = 365000

type state struct {
	Today       int
	Plans       map[string]*tariff
	BandIDs     map[string]bool
	Contracts   map[string]*contract
	Events      map[string]*event
	Adjustments map[string]adjustment
	Invoices    map[string]*invoice
	Deposits    map[string]*deposit
	Payments    map[string]payment
	Disputes    map[string]*dispute
	Reports     map[string]report
}

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := state{
		Today: 1, Plans: make(map[string]*tariff), BandIDs: make(map[string]bool),
		Contracts: make(map[string]*contract), Events: make(map[string]*event),
		Adjustments: make(map[string]adjustment), Invoices: make(map[string]*invoice),
		Deposits: make(map[string]*deposit), Payments: make(map[string]payment),
		Disputes: make(map[string]*dispute), Reports: make(map[string]report),
	}
	if previous != nil {
		if err := json.Unmarshal(previous, &s); err != nil {
			panic(err)
		}
	}
	r := s.execute(c, call)
	if r.Code != "ok" || r.Rows != nil {
		return previous, r
	}
	next, err := json.Marshal(&s)
	if err != nil {
		panic(err)
	}
	return next, r
}

func (s *state) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today || c.Day > lastDay {
			return result("stale")
		}
		s.Today = c.Day
		return result("ok")
	case "plan", "band", "seal", "withdraw", "price":
		return s.catalog(c)
	case "apply":
		return s.apply(c, call)
	case "activate", "cancel", "change", "stop", "contract", "estimate", "renew", "terminate":
		sub := s.Contracts[c.ID]
		if sub == nil {
			return result("missing")
		}
		return s.manage(sub, c, call)
	case "event", "adjust", "reading":
		return s.meter(c)
	case "bill":
		return s.bill(c)
	case "invoice", "earned", "export":
		inv := s.Invoices[c.ID]
		if inv == nil {
			return result("missing")
		}
		switch c.Op {
		case "earned":
			return s.earned(inv, c)
		case "export":
			return inv.export(c.ID, call)
		default:
			return inv.details(c)
		}
	case "deposit", "pay", "wallet":
		return s.wallet(c)
	case "dispute", "resolve", "decision":
		return s.review(c)
	case "sealbook", "report":
		return s.reconcile(c)
	default:
		return result("unknown")
	}
}

func result(code string) wire.Result { return wire.Result{Code: code} }

func row(id string, fields ...any) wire.Result {
	values := make([]string, len(fields))
	for i, f := range fields {
		values[i] = fmt.Sprint(f)
		if values[i] == "" {
			values[i] = "-"
		}
	}
	return wire.Result{Code: "ok", Rows: map[string]string{id: strings.Join(values, ":")}}
}

func contact(call wire.Call, service string, req wire.Command) wire.Result {
	r := call(service, req)
	if r.Code == "offline" || r.Code == "lost" {
		return result("deferred")
	}
	return r
}
