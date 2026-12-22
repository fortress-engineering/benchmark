// Package border connects independent customs and transit authorities to wire.
package border

import (
	"fmt"
	"strings"

	"network/group/border/internal/customs"
	"network/group/border/internal/transit"
	"network/wire"
)

func Customs(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	r := load(previous, "customs", customs.New)
	if reply, read := customsRead(r, c); read {
		return previous, reply
	}
	failure := customsWrite(r, c, peers{call})
	return commit(previous, "customs", r, failure)
}

func Transit(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	l := load(previous, "transit", transit.New)
	if reply, read := transitRead(l, c); read {
		return previous, reply
	}
	failure := transitWrite(l, c, peers{call})
	return commit(previous, "transit", l, failure)
}

func fields(values ...any) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = fmt.Sprint(value)
		if parts[i] == "" {
			parts[i] = "-"
		}
	}
	return strings.Join(parts, ":")
}

func row(id string, values ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: fields(values...)}}
}
