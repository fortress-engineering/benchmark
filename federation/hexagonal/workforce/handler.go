// Package workforce connects two independent business cores to the network.
// The entry points share transport mechanics only. Even local roster reads
// from payroll go through the deployment's peer routing.
package workforce

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"network/group/workforce/internal/payroll"
	"network/group/workforce/internal/roster"
	"network/wire"
)

func Roster(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	calendar := load(previous, "roster", roster.New)
	reply := schedule(calendar, c, charter{call})
	return finish(previous, "roster", calendar, reply)
}

func Payroll(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	ledger := load(previous, "payroll", payroll.New)
	reply := settle(ledger, c, call)
	return finish(previous, "payroll", ledger, reply)
}

// Protect the inner snapshot independently of the version of the host
// envelope. Only a nil snapshot indicates a newly created authority.
func digest(service string, data []byte) []byte {
	h := sha256.New()
	h.Write([]byte(service))
	h.Write(data)
	return h.Sum(nil)
}

func load[T any](previous []byte, service string, fresh func() *T) *T {
	if previous == nil {
		return fresh()
	}
	if len(previous) <= sha256.Size || !bytes.Equal(previous[:sha256.Size], digest(service, previous[sha256.Size:])) {
		panic("invalid " + service + " snapshot")
	}
	var state *T
	if err := json.Unmarshal(previous[sha256.Size:], &state); err != nil || state == nil {
		panic("invalid " + service + " records")
	}
	return state
}

func finish(previous []byte, service string, state any, reply wire.Result) ([]byte, wire.Result) {
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	data, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return append(digest(service, data), data...), reply
}

func status(code string) wire.Result            { return wire.Result{Code: code} }
func rows(values map[string]string) wire.Result { return wire.Result{Code: "ok", Rows: values} }
func one(key, format string, fields ...any) wire.Result {
	return rows(map[string]string{key: fmt.Sprintf(format, fields...)})
}

func identifier(value string) string {
	if value == "" {
		return "-"
	}
	return value
}
