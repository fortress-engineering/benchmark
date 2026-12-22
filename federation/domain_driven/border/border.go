// Package border exposes two independently committed authorities.
// Transit sees Customs only through the published peer projections.
package border

import (
	"network/group/border/internal/customs"
	"network/group/border/internal/transit"
	"network/wire"
)

func Customs(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return customs.Handle(previous, c, call)
}

func Transit(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return transit.Handle(previous, c, call)
}
