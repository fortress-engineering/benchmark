package adapter

import (
	"encoding/json"
	"network/internal/application"
	"network/wire"
)

func Sales(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := application.NewSales()
	if previous != nil {
		if err := json.Unmarshal(previous, s); err != nil {
			panic(err)
		}
	}
	cmd := application.SalesCommand{
		Command: application.Command{
			Op: c.Op, ID: c.ID, Ref: c.Ref, SKU: c.SKU, Site: c.Site, Actor: c.Actor, Kind: c.Kind,
			Units: c.Units, Amount: c.Amount, Tax: c.Tax, Day: c.Day,
		},
		Key: c.Key,
	}
	r := s.Handle(cmd, distribution{gateway{call}})
	if r.Fault != "" {
		return previous, wire.Result{Code: string(r.Fault)}
	}
	reply := wire.Result{Code: "ok"}
	if r.View != nil {
		reply.Rows = map[string]string{r.Key: presentSales(r.View, c.Version)}
		return previous, reply
	}
	next, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return next, reply
}
