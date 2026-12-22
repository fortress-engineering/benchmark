package adapter

import (
	"encoding/json"
	"network/internal/application"
	"network/wire"
)

func Merchant(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	merchant := application.NewMerchant()
	remote := gateway{call}
	providers := application.Providers{Receiving: remote, Clearing: remote, Shipping: remote}
	return execute(previous, c, merchant, func(cmd application.Command) application.Result {
		return merchant.Handle(cmd, providers)
	})
}

func Warehouse(previous []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
	warehouse := application.NewWarehouse()
	return execute(previous, c, warehouse, warehouse.Handle)
}

func execute(previous []byte, c wire.Command, state any, run func(application.Command) application.Result) ([]byte, wire.Result) {
	if previous != nil {
		if err := json.Unmarshal(previous, state); err != nil {
			panic(err)
		}
	}
	result := run(application.Command{
		Op: c.Op, ID: c.ID, Ref: c.Ref, SKU: c.SKU, Site: c.Site, Actor: c.Actor, Kind: c.Kind,
		Units: c.Units, Amount: c.Amount, Tax: c.Tax, Day: c.Day,
	})
	if result.Fault != "" {
		return previous, wire.Result{Code: string(result.Fault)}
	}
	reply := wire.Result{Code: "ok"}
	if result.View != nil {
		reply.Rows = map[string]string{result.Key: present(result.View, c.Version)}
		return previous, reply
	}
	next, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return next, reply
}
