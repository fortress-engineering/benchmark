// Package workforce provides the roster and payroll authorities. Their only
// business-data exchange is through the deployed wire projections.
package workforce

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

func result(code string) wire.Result { return wire.Result{Code: code} }

func rows(values map[string]string) wire.Result {
	return wire.Result{Code: "ok", Rows: values}
}

func row(id, format string, args ...any) wire.Result {
	return rows(map[string]string{id: fmt.Sprintf(format, args...)})
}

// Bind the private payload to its authority even in a v1 host envelope.
func restore(previous []byte, authority string, target any) {
	if previous == nil {
		return
	}
	if len(previous) <= sha256.Size {
		panic("truncated workforce snapshot")
	}
	data := previous[sha256.Size:]
	digest := sha256.Sum256(data)
	if !bytes.Equal(previous[:sha256.Size], digest[:]) || !bytes.HasPrefix(data, []byte(authority)) {
		panic("invalid workforce snapshot")
	}
	if err := json.Unmarshal(data[len(authority):], target); err != nil {
		panic(err)
	}
}

func finish(previous []byte, authority string, state any, reply wire.Result) ([]byte, wire.Result) {
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	raw, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	data := append([]byte(authority), raw...)
	digest := sha256.Sum256(data)
	return append(digest[:], data...), reply
}

func contact(call wire.Call, service string, c wire.Command) wire.Result {
	res := call(service, c)
	if res.Code == "offline" || res.Code == "lost" {
		return result("deferred")
	}
	return res
}

func fields(reply wire.Result, id string, count int) []string {
	values := strings.Split(reply.Rows[id], ":")
	if len(values) != count {
		panic("invalid peer projection")
	}
	return values
}

func number(value string) int {
	n, err := strconv.Atoi(value)
	if err != nil {
		panic(err)
	}
	return n
}
