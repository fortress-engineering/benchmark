// Package fleet manages inter-depot journeys and cargo in transit.
package fleet

import (
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

const lastDay = 365000

type fleet struct {
	Today      int
	Terminals  map[string]*terminal
	Lanes      map[string]*lane
	Trucks     map[string]*truck
	Drivers    map[string]*driver
	Trips      map[string]*trip
	Cargo      map[string]*cargo
	Readings   map[string]reading
	Claims     map[string]*claim
	Statements map[string]statement
}

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	f := fleet{
		Today:      1,
		Terminals:  make(map[string]*terminal),
		Lanes:      make(map[string]*lane),
		Trucks:     make(map[string]*truck),
		Drivers:    make(map[string]*driver),
		Trips:      make(map[string]*trip),
		Cargo:      make(map[string]*cargo),
		Readings:   make(map[string]reading),
		Claims:     make(map[string]*claim),
		Statements: make(map[string]statement),
	}
	if previous != nil {
		if err := json.Unmarshal(previous, &f); err != nil {
			panic(err)
		}
	}
	r := f.execute(c, call)
	if r.Code != "ok" || r.Rows != nil {
		return previous, r
	}
	next, err := json.Marshal(&f)
	if err != nil {
		panic(err)
	}
	return next, r
}

func (f *fleet) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= f.Today || c.Day > lastDay {
			return result("stale")
		}
		f.Today = c.Day
		return result("ok")
	case "terminal", "lane", "embargo", "reopen", "handling":
		return f.network(c)
	case "path":
		return f.path(c)
	case "vehicle", "ground", "restore", "license", "schedule":
		return f.resources(c)
	case "run":
		return f.plan(c)
	case "reading", "climate":
		return f.monitor(c)
	case "freight":
		return f.book(c)
	case "claim", "settle":
		return f.insurance(c)
	case "seal", "statement":
		return f.report(c)
	case "withdraw", "depart", "arrive", "trip", "finish", "economics":
		t := f.Trips[c.ID]
		if t == nil {
			return result("missing")
		}
		return f.journey(t, c)
	case "cancel", "commit", "reserve", "load", "unload", "test", "receive", "cargo", "cost":
		item := f.Cargo[c.ID]
		if item == nil {
			return result("missing")
		}
		return f.custody(item, c, call)
	default:
		return result("unknown")
	}
}

func result(code string) wire.Result { return wire.Result{Code: code} }

func row(id string, fields ...any) wire.Result {
	parts := make([]string, len(fields))
	for i, v := range fields {
		parts[i] = fmt.Sprint(v)
		if parts[i] == "" {
			parts[i] = "-"
		}
	}
	return wire.Result{Code: "ok", Rows: map[string]string{id: strings.Join(parts, ":")}}
}
