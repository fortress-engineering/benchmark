// Package workforce exposes two independent authorities to the network host.
package workforce

import (
	"network/group/workforce/internal/exchange"
	"network/group/workforce/internal/payroll"
	"network/group/workforce/internal/roster"
	"network/wire"
)

func Roster(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return exchange.Handle("roster", roster.New(), previous, c, call)
}

func Payroll(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return exchange.Handle("payroll", payroll.New(), previous, c, call)
}
