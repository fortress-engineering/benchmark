// Package reporting implements the revenue recognition and consolidation authorities.
package reporting

import (
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

// Each command operates on a private decoded snapshot. Only a successful
// mutation serializes it. A read or failed peer call retains the exact bytes.
func finish(previous []byte, state any, reply wire.Result) ([]byte, wire.Result) {
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	data, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return data, reply
}

func result(code string) wire.Result { return wire.Result{Code: code} }

func rows(records map[string]string) wire.Result { return wire.Result{Code: "ok", Rows: records} }

func row(id string, values ...any) wire.Result {
	return rows(map[string]string{id: fields(values...)})
}

func fields(values ...any) string {
	var b strings.Builder
	for i, v := range values {
		if i > 0 {
			b.WriteByte(':')
		}
		if v == "" {
			b.WriteByte('-')
		} else {
			fmt.Fprint(&b, v)
		}
	}
	return b.String()
}

func positive(n int) bool { return n >= 1 && n <= 1_000_000 }
func date(day int) bool   { return day >= 1 && day <= 365_000 }

func contact(call wire.Call, service string, c wire.Command) wire.Result {
	reply := call(service, c)
	if reply.Code == "offline" || reply.Code == "lost" {
		return result("deferred")
	}
	return reply
}

func lookup(call wire.Call, service, op, id string) ([]string, wire.Result) {
	reply := contact(call, service, wire.Command{Op: op, ID: id})
	if reply.Code != "ok" {
		return nil, reply
	}
	return strings.Split(reply.Rows[id], ":"), reply
}
