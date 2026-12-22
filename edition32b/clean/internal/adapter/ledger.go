package adapter

import (
	"encoding/json"
	"network/internal/application"
	"network/wire"
)

func Ledger(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	accounts := application.NewAccounting()
	if previous != nil {
		if err := json.Unmarshal(previous, accounts); err != nil {
			panic(err)
		}
	}
	cmd := application.LedgerCommand{Key: c.Key, Command: application.Command{
		Op: c.Op, ID: c.ID, Ref: c.Ref, Kind: c.Kind, Day: c.Day, Actor: c.Actor, Units: c.Units, Amount: c.Amount,
	}}
	result := accounts.Handle(cmd, gateway{call})
	if result.Fault != "" {
		return previous, wire.Result{Code: string(result.Fault)}
	}
	if result.View != nil {
		return previous, wire.Result{Code: "ok", Rows: presentLedger(result, c.Op, c.Version)}
	}
	next, err := json.Marshal(accounts)
	if err != nil {
		panic(err)
	}
	return next, wire.Result{Code: "ok"}
}
