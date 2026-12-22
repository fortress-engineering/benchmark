// Package capital adapts wire transactions to independent lending and cash
// control offices. Only this outer package knows transport or storage formats.
package capital

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

var (
	_ wire.Handler = Factor
	_ wire.Handler = Control
)

func commit(previous []byte, state any, fail string) ([]byte, wire.Result) {
	if fail != "" {
		return previous, wire.Result{Code: fail}
	}
	data, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return data, wire.Result{Code: "ok"}
}

func row(id, value string) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: value}}
}

func identifier(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

type gateway struct{ call wire.Call }

func (g gateway) send(service string, command wire.Command) (map[string]string, string) {
	result := g.call(service, command)
	switch result.Code {
	case "ok":
		return result.Rows, ""
	case "offline", "lost":
		return nil, "deferred"
	default:
		return nil, result.Code
	}
}

func (g gateway) read(service, op, id string, width int) ([]string, string) {
	rows, fail := g.send(service, wire.Command{Op: op, ID: id})
	if fail != "" {
		return nil, fail
	}
	fields := strings.Split(rows[id], ":")
	if len(fields) != width {
		panic(fmt.Sprintf("invalid %s.%s projection", service, op))
	}
	return fields, ""
}

func number(field string) int64 {
	n, err := strconv.ParseInt(field, 10, 64)
	if err != nil {
		panic(err)
	}
	return n
}
