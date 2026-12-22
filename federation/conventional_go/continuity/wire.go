// Package continuity implements the outage and cover authorities.
// Each command works on a private copy of its authority's snapshot.
package continuity

import (
	"encoding/json"
	"strconv"
	"strings"

	"network/wire"
)

func result(code string) wire.Result { return wire.Result{Code: code} }

func rows(values map[string]string) wire.Result { return wire.Result{Code: "ok", Rows: values} }

func row(id, value string) wire.Result { return rows(map[string]string{id: value}) }

func identifier(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func finish(previous []byte, state any, reply wire.Result) ([]byte, wire.Result) {
	// Reads always have a non-nil row map, even when it is empty.
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	data, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return data, reply
}

func contact(call wire.Call, service string, cmd wire.Command) wire.Result {
	reply := call(service, cmd)
	if reply.Code == "lost" || reply.Code == "offline" {
		return result("deferred")
	}
	return reply
}

func projection(call wire.Call, service, op, id string, size int) ([]string, wire.Result) {
	r := contact(call, service, wire.Command{Op: op, ID: id})
	if r.Code != "ok" {
		return nil, r
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != size {
		panic("invalid " + service + "." + op + " row")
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
