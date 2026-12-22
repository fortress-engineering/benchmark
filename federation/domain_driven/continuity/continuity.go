// Package continuity exposes two independently committed group authorities.
package continuity

import (
	"network/group/continuity/internal/field"
	"network/group/continuity/internal/indemnity"
	"network/wire"
)

// Outage manages dependencies, incidents and restoration.
func Outage(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return field.Handle(previous, c, call)
}

// Cover underwrites policies and settles losses against their aggregate limits.
func Cover(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return indemnity.Handle(previous, c, call)
}
