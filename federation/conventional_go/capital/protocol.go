// Package capital implements independent receivables financing and cash control authorities.
package capital

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

// Only mutations install a new snapshot. In particular, a read keeps the
// original bytes even if the host migrates its outer envelope.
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

func code(s string) wire.Result { return wire.Result{Code: s} }

func row(id, format string, values ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: fmt.Sprintf(format, values...)}}
}

func identifier(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func contact(call wire.Call, service string, c wire.Command) wire.Result {
	r := call(service, c)
	if r.Code == "offline" || r.Code == "lost" {
		return code("deferred")
	}
	return r
}

func lookup(call wire.Call, service, op, id string, columns int) ([]string, wire.Result) {
	r := contact(call, service, wire.Command{Op: op, ID: id})
	if r.Code != "ok" {
		return nil, r
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != columns {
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
