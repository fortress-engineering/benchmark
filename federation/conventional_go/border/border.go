// Package border implements the customs and transit authorities. Each handler
// owns one snapshot and communicates with its peers only over wire.Call.
package border

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

// Handlers work on a private decoded copy. Reads and rejected commands keep
// the original bytes, even when a peer has already committed.
func finish(previous []byte, state any, reply wire.Result) ([]byte, wire.Result) {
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

func row(id, format string, values ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: fmt.Sprintf(format, values...)}}
}

func identifier(id string) string {
	if id == "" {
		return "-"
	}
	return id
}

func peer(call wire.Call, service string, cmd wire.Command) wire.Result {
	r := call(service, cmd)
	if r.Code == "offline" || r.Code == "lost" {
		return result("deferred")
	}
	return r
}

func projection(call wire.Call, service, op, id string, width int) ([]string, wire.Result) {
	r := peer(call, service, wire.Command{Op: op, ID: id})
	if r.Code != "ok" {
		return nil, r
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != width {
		panic("invalid " + service + "." + op + " projection")
	}
	return fields, r
}

func number(field string) int {
	n, err := strconv.Atoi(field)
	if err != nil {
		panic(err)
	}
	return n
}
