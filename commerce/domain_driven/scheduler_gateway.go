package main

import (
	"network/decision"
	"network/wire"
	"network/workflow"
)

type commercialActions struct{ gateway }

var actionRoutes = map[string]struct{ service, op string }{
	"payment":   {"merchant", "send"},
	"dock":      {"merchant", "collect"},
	"label":     {"merchant", "tender"},
	"payVendor": {"supply", "remit"},
	"restock":   {"supply", "putaway"},
	"sale":      {"sales", "export"},
	"repair":    {"service", "release"},
	"produce":   {"plant", "store"},
	"freight":   {"fleet", "receive"},
	"receipt":   {"subscription", "export"},
	"relief":    {"assurance", "issue"},
	"hire":      {"rental", "settle"},
}

func (g commercialActions) Execute(a workflow.Action) decision.Code {
	route, ok := actionRoutes[a.Kind]
	if !ok {
		return decision.Invalid
	}
	_, d := g.contact(route.service, wire.Command{Op: route.op, ID: a.Key})
	return d
}
