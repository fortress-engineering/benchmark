package adapter

import (
	"encoding/json"
	"network/internal/application"
	"network/wire"
)

func Rental(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	r := application.NewRental()
	if previous != nil {
		if err := json.Unmarshal(previous, r); err != nil {
			panic(err)
		}
	}
	cmd := application.RentalCommand{
		Command: application.Command{Op: c.Op, ID: c.ID, Ref: c.Ref, SKU: c.SKU, Site: c.Site, Actor: c.Actor, Kind: c.Kind, Units: c.Units, Amount: c.Amount, Tax: c.Tax, Day: c.Day},
		Key:     c.Key,
	}
	result := r.Handle(cmd, rentalPeers{gateway{call}})
	if result.Fault != "" {
		return previous, wire.Result{Code: string(result.Fault)}
	}
	if result.View != nil {
		return previous, wire.Result{Code: "ok", Rows: presentRental(result, c.Version)}
	}
	next, err := json.Marshal(r)
	if err != nil {
		panic(err)
	}
	return next, wire.Result{Code: "ok"}
}
