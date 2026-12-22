package host

import (
	"network/application"
	"network/wire"
)

type executionAdapter struct{ call wire.Call }

var destinations = map[string]struct{ service, op string }{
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

func (a executionAdapter) Execute(kind, key string) application.Status {
	d, ok := destinations[kind]
	if !ok {
		return application.Invalid
	}
	return outcome(a.call(d.service, wire.Command{Op: d.op, ID: key}))
}
