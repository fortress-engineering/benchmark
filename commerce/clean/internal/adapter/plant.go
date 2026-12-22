package adapter

import (
	"encoding/json"
	"network/internal/application"
	"network/internal/domain"
	"network/wire"
)

type plantStock struct{ gateway }

const plantPrefix = "M~"

func (p plantStock) Reserve(id, site, sku string, units int) domain.Fault {
	_, f := p.request("warehouse", wire.Command{Op: "reserve", ID: plantPrefix + id, Site: site, SKU: sku, Units: units})
	return f
}

func (p plantStock) Dispatch(id string) domain.Fault {
	_, f := p.request("warehouse", wire.Command{Op: "dispatch", ID: plantPrefix + id})
	return f
}

func (p plantStock) Receive(id, site, sku string, units int) domain.Fault {
	_, f := p.request("warehouse", wire.Command{Op: "receive", ID: plantPrefix + id, Site: site, SKU: sku, Units: units})
	return f
}

func Plant(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	p := application.NewPlant()
	if previous != nil {
		if err := json.Unmarshal(previous, p); err != nil {
			panic(err)
		}
	}
	cmd := application.PlantCommand{Key: c.Key, Command: application.Command{
		Op: c.Op, ID: c.ID, Ref: c.Ref, Site: c.Site, Actor: c.Actor, SKU: c.SKU, Kind: c.Kind,
		Units: c.Units, Amount: c.Amount, Tax: c.Tax, Day: c.Day,
	}}
	result := p.Handle(cmd, plantStock{gateway{call}})
	if result.Fault != "" {
		return previous, wire.Result{Code: string(result.Fault)}
	}
	if result.View != nil {
		return previous, wire.Result{Code: "ok", Rows: presentPlant(result, c.Version)}
	}
	next, err := json.Marshal(p)
	if err != nil {
		panic(err)
	}
	return next, wire.Result{Code: "ok"}
}
