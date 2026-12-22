// Package energy implements the independent metering and grid authorities.
package energy

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

// The host checks the envelope digest. Decode into a new, command-local
// snapshot and fail closed on malformed payloads.
func decode(previous []byte, state any) {
	if err := json.Unmarshal(previous, state); err != nil {
		panic(err)
	}
}

func finish(previous []byte, state any, reply wire.Result) ([]byte, wire.Result) {
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	payload, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return payload, reply
}

func result(code string) wire.Result          { return wire.Result{Code: code} }
func rows(data map[string]string) wire.Result { return wire.Result{Code: "ok", Rows: data} }

func row(id, format string, args ...any) wire.Result {
	return rows(map[string]string{id: fmt.Sprintf(format, args...)})
}

func identifier(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func request(call wire.Call, service string, cmd wire.Command) wire.Result {
	r := call(service, cmd)
	if r.Code == "lost" || r.Code == "offline" {
		return result("deferred")
	}
	return r
}

func projection(call wire.Call, service, op, id string, width int) ([]string, wire.Result) {
	r := request(call, service, wire.Command{Op: op, ID: id})
	if r.Code != "ok" {
		return nil, r
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != width {
		panic("invalid " + service + "." + op + " projection")
	}
	return fields, r
}

func number(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		panic(err)
	}
	return n
}
