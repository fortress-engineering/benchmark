// Package energy connects the network host to two independent authorities.
// Only the boundary knows command fields, projection formats and snapshot bytes.
package energy

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

// The host protects the outer envelope. Bind the inner representation to its
// authority too, so a malformed or substituted payload never becomes fresh state.
func snapshot[T any](name string, state *T) []byte {
	data, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	digest := sha256.Sum256(append([]byte(name), data...))
	return append(digest[:], data...)
}

func restore[T any](name string, previous []byte, newState func() *T) *T {
	if previous == nil {
		return newState()
	}
	if len(previous) <= sha256.Size {
		panic("truncated " + name + " snapshot")
	}
	data := previous[sha256.Size:]
	digest := sha256.Sum256(append([]byte(name), data...))
	var state *T
	if !bytes.Equal(previous[:sha256.Size], digest[:]) || json.Unmarshal(data, &state) != nil || state == nil {
		panic("corrupt " + name + " snapshot")
	}
	return state
}

func reply[T any](name string, previous []byte, state *T, rows map[string]string, problem string) ([]byte, wire.Result) {
	if problem != "" {
		return previous, wire.Result{Code: problem}
	}
	if rows == nil {
		previous = snapshot(name, state)
	}
	return previous, wire.Result{Code: "ok", Rows: rows}
}

func fields(values ...any) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = fmt.Sprint(v)
		if parts[i] == "" {
			parts[i] = "-"
		}
	}
	return strings.Join(parts, ":")
}

func one(id string, values ...any) map[string]string {
	return map[string]string{id: fields(values...)}
}
