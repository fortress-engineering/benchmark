// Package workforce connects the independent roster and payroll applications
// to the host snapshot, command and peer protocols.
package workforce

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

type rows map[string]string

func one(id string, fields ...any) rows {
	return rows{id: row(fields...)}
}

func row(fields ...any) string {
	values := make([]string, len(fields))
	for i, f := range fields {
		values[i] = fmt.Sprint(f)
		if values[i] == "" {
			values[i] = "-"
		}
	}
	return strings.Join(values, ":")
}

// Bind the private payload to its service even in a legacy host envelope.
func restore[T any](service string, previous []byte, fresh func() *T) *T {
	if previous == nil {
		return fresh()
	}
	if len(previous) <= sha256.Size {
		panic("truncated " + service + " snapshot")
	}
	payload := previous[sha256.Size:]
	digest := sha256.Sum256(append([]byte(service), payload...))
	if !bytes.Equal(previous[:sha256.Size], digest[:]) {
		panic("invalid " + service + " snapshot")
	}
	var state *T
	if err := json.Unmarshal(payload, &state); err != nil || state == nil {
		panic("corrupt " + service + " state")
	}
	return state
}

// Every command owns its decoded state. Queries and rejections retain the
// original bytes, even after a peer has committed independently.
func finish(service string, previous []byte, state any, output rows, err string) ([]byte, wire.Result) {
	if err != "" {
		return previous, wire.Result{Code: err}
	}
	result := wire.Result{Code: "ok", Rows: output}
	if output != nil {
		return previous, result
	}
	payload, e := json.Marshal(state)
	if e != nil {
		panic(e)
	}
	digest := sha256.Sum256(append([]byte(service), payload...))
	return append(digest[:], payload...), result
}
