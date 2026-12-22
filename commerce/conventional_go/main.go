package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"network/assurance"
	"network/fleet"
	"network/ledger"
	"network/rental"
	"network/scheduler"
	"network/subscription"
	"network/wire"
)

func main() {
	wire.Register("supply", supply)
	wire.Register("sales", sales)
	wire.Register("service", service)
	wire.Register("plant", plant)
	wire.Register("ledger", ledger.Handle)
	wire.Register("fleet", fleet.Handle)
	wire.Register("subscription", subscription.Handle)
	wire.Register("assurance", assurance.Handle)
	wire.Register("rental", rental.Handle)
	wire.Register("scheduler", scheduler.Handle)
	wire.Register("count", counting)
	wire.Run(merchant, warehouse)
}

func restore(previous []byte, state any) {
	if previous != nil {
		if err := json.Unmarshal(previous, state); err != nil {
			panic(err) // Stop before replacing an unreadable snapshot.
		}
	}
}

// Commands work on private copies. Discard even incidental changes on errors
// and return the exact original snapshot for projections.
func commit(previous []byte, state any, reply wire.Result) ([]byte, wire.Result) {
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	next, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return next, reply
}

func result(code string) wire.Result {
	return wire.Result{Code: code}
}

func row(id string, fields ...any) wire.Result {
	values := make([]string, len(fields))
	for i, field := range fields {
		value := fmt.Sprint(field)
		if value == "" {
			value = "-"
		}
		values[i] = value
	}
	return wire.Result{Code: "ok", Rows: map[string]string{id: strings.Join(values, ":")}}
}

func contact(call wire.Call, service string, request wire.Command) wire.Result {
	reply := call(service, request)
	switch reply.Code {
	case "offline", "lost":
		return result("deferred")
	}
	return reply
}
