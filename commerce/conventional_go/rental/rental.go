// Package rental manages serialized equipment, its bookings and renter balances.
package rental

import (
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

const lastDay = 365000

type registry struct {
	Today     int
	Classes   map[string]*class
	Assets    map[string]*asset
	Snapshots map[string]*capital
	Rates     map[string]*tariff
	Renters   map[string]*renter
	Movements map[string]movement
	Bookings  map[string]*booking
	Payments  map[string]payment
	Jobs      map[string]*job
}

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	r := registry{
		Today:     1,
		Classes:   make(map[string]*class),
		Assets:    make(map[string]*asset),
		Snapshots: make(map[string]*capital),
		Rates:     make(map[string]*tariff),
		Renters:   make(map[string]*renter),
		Movements: make(map[string]movement),
		Bookings:  make(map[string]*booking),
		Payments:  make(map[string]payment),
		Jobs:      make(map[string]*job),
	}
	if previous != nil {
		if err := json.Unmarshal(previous, &r); err != nil {
			panic(err)
		}
	}
	reply := r.execute(c, call)
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	next, err := json.Marshal(&r)
	if err != nil {
		panic(err)
	}
	return next, reply
}

func (r *registry) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= r.Today || c.Day > lastDay {
			return result("stale")
		}
		r.Today = c.Day
		return result("ok")
	case "class", "acquire", "reserve", "commission", "retire", "asset", "inspect", "value", "performance":
		return r.equipment(c, call)
	case "snapshot", "capital":
		return r.capitalReport(c)
	case "renter", "insure", "wallet", "deposit", "withdraw", "lien":
		return r.account(c, call)
	case "rate":
		return r.addRate(c)
	case "find":
		return r.find(c)
	case "calendar":
		return r.calendar(c.ID)
	case "book":
		return r.book(c)
	case "pay":
		return r.pay(c)
	case "extend", "cancel", "pickup", "booking", "return", "assess", "invoice", "settle":
		b := r.Bookings[c.ID]
		if b == nil {
			return result("missing")
		}
		return r.manage(b, c, call)
	case "work", "secure", "install", "certify", "maintenance":
		return r.maintenance(c, call)
	default:
		return result("unknown")
	}
}

func result(code string) wire.Result { return wire.Result{Code: code} }

func row(id string, fields ...any) wire.Result {
	values := make([]string, len(fields))
	for i, v := range fields {
		values[i] = fmt.Sprint(v)
		if values[i] == "" {
			values[i] = "-"
		}
	}
	return wire.Result{Code: "ok", Rows: map[string]string{id: strings.Join(values, ":")}}
}
