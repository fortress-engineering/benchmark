// Package energy exposes the independent utility and purchasing authorities.
package energy

import (
	"network/group/energy/internal/grid"
	"network/group/energy/internal/metering"
	"network/wire"
)

func Metering(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return metering.Handle(previous, c, call)
}

func Grid(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return grid.Handle(previous, c, call)
}
