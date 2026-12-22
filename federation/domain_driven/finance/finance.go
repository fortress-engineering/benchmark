// Package finance publishes two independent authorities. Each invocation
// loads and commits only the state of the addressed bounded context.
package finance

import (
	"network/group/finance/charter"
	"network/group/finance/treasury"
	"network/wire"
)

func Charter(previous []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
	return charter.Handle(previous, c)
}

func Treasury(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return treasury.Handle(previous, c, call)
}
