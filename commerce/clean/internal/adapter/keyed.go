package adapter

import (
	"encoding/json"
	"network/internal/application"
	"network/wire"
)

// Like execute, but preserves the command key and supports set projections.
func executeKeyed(previous []byte, c wire.Command, state any, run func(application.KeyedCommand) application.Result, presentRows func(application.Result, int) map[string]string) ([]byte, wire.Result) {
	if previous != nil {
		if err := json.Unmarshal(previous, state); err != nil {
			panic(err)
		}
	}
	result := run(application.KeyedCommand{
		Command: application.Command{Op: c.Op, ID: c.ID, Ref: c.Ref, SKU: c.SKU, Site: c.Site, Actor: c.Actor, Kind: c.Kind, Units: c.Units, Amount: c.Amount, Tax: c.Tax, Day: c.Day},
		Key:     c.Key,
	})
	if result.Fault != "" {
		return previous, wire.Result{Code: string(result.Fault)}
	}
	if result.View != nil {
		return previous, wire.Result{Code: "ok", Rows: presentRows(result, c.Version)}
	}
	next, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return next, wire.Result{Code: "ok"}
}
