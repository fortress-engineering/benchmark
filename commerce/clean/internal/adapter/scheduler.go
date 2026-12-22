package adapter

import (
	"network/internal/application"
	"network/internal/domain"
	"network/wire"
)

func Scheduler(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := application.NewScheduler()
	return executeKeyed(previous, c, s, func(cmd application.KeyedCommand) application.Result {
		return s.Handle(cmd, workPeers{gateway{call}})
	}, presentScheduler)
}

type workPeers struct{ gateway }

var workRoutes = map[domain.WorkAction]struct{ service, op string }{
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

func (p workPeers) Execute(kind domain.WorkAction, key string) domain.Fault {
	route, ok := workRoutes[kind]
	if !ok {
		return domain.Invalid
	}
	_, f := p.request(route.service, wire.Command{Op: route.op, ID: key})
	return f
}
