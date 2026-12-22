// Package records implements the filing and disclosure authorities.
// Each command works on a private snapshot of just one authority.
package records

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

type authority interface {
	execute(wire.Command, wire.Call) wire.Result
}

// Keep the business payload independent of the host's storage format.
// Bind the checksum to the authority so a misdirected snapshot fails closed.
func transact(name string, state authority, previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	checksum := func(data []byte) []byte {
		h := sha256.New()
		h.Write([]byte(name))
		h.Write(data)
		return h.Sum(nil)
	}
	if previous != nil {
		if len(previous) <= sha256.Size || !bytes.Equal(previous[:sha256.Size], checksum(previous[sha256.Size:])) {
			return previous, result("corrupt")
		}
		if err := json.Unmarshal(previous[sha256.Size:], state); err != nil {
			return previous, result("corrupt")
		}
	}
	reply := state.execute(c, call)
	if reply.Code == "offline" || reply.Code == "lost" {
		reply = result("deferred")
	}
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	data, err := json.Marshal(state)
	if err != nil {
		return previous, result("corrupt")
	}
	return append(checksum(data), data...), reply
}

func result(code string) wire.Result            { return wire.Result{Code: code} }
func rows(values map[string]string) wire.Result { return wire.Result{Code: "ok", Rows: values} }
func row(id, format string, args ...any) wire.Result {
	return rows(map[string]string{id: fmt.Sprintf(format, args...)})
}

func lookup(call wire.Call, service, op, id string, width int) ([]string, wire.Result) {
	reply := call(service, wire.Command{Op: op, ID: id})
	if reply.Code != "ok" {
		return nil, reply
	}
	fields := strings.Split(reply.Rows[id], ":")
	if len(fields) != width {
		return nil, result("corrupt")
	}
	return fields, reply
}
