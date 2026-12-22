package adapter

import (
	"encoding/json"
	"network/internal/application"
	"network/internal/domain"
	"network/wire"
)

func Fleet(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	f := application.NewFleet()
	if previous != nil {
		if err := json.Unmarshal(previous, f); err != nil {
			panic(err)
		}
	}
	cmd := application.FleetCommand{
		Command: application.Command{Op: c.Op, ID: c.ID, Ref: c.Ref, SKU: c.SKU, Site: c.Site, Actor: c.Actor, Kind: c.Kind,
			Units: c.Units, Amount: c.Amount, Tax: c.Tax, Day: c.Day},
		Key: c.Key,
	}
	result := f.Handle(cmd, freightStock{gateway{call}})
	if result.Fault != "" {
		return previous, wire.Result{Code: string(result.Fault)}
	}
	reply := wire.Result{Code: "ok"}
	if result.View != nil {
		reply.Rows = map[string]string{result.Key: presentFleet(result.View, c.Version)}
		return previous, reply
	}
	next, err := json.Marshal(f)
	if err != nil {
		panic(err)
	}
	return next, reply
}

type freightStock struct{ gateway }

const freightPrefix = "W~"

func (p freightStock) Reserve(id, site, sku string, units int) domain.Fault {
	_, err := p.request("warehouse", wire.Command{Op: "reserve", ID: freightPrefix + id, Site: site, SKU: sku, Units: units})
	return err
}

func (p freightStock) Dispatch(id string) domain.Fault {
	_, err := p.request("warehouse", wire.Command{Op: "dispatch", ID: freightPrefix + id})
	return err
}

func (p freightStock) Receive(id, site, sku string, units int) domain.Fault {
	_, err := p.request("warehouse", wire.Command{Op: "receive", ID: freightPrefix + id, Site: site, SKU: sku, Units: units})
	return err
}
