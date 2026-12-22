// Package continuity adapts two independently persisted authorities to the network.
package continuity

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

// Keep the authority identity in the integrity check even in a legacy host
// envelope. Never interpret an empty or malformed record as a fresh authority.
func digest(authority string, payload []byte) []byte {
	h := sha256.New()
	h.Write([]byte(authority))
	h.Write(payload)
	return h.Sum(nil)
}

// A command owns a fresh object graph. Only successful mutations publish it.
// Reads retain the exact original bytes, including a nil initial snapshot.
func transact[T any](prior []byte, authority string, newState func() *T, run func(*T) (map[string]string, string)) ([]byte, wire.Result) {
	var state *T
	if prior == nil {
		state = newState()
	} else {
		if len(prior) <= sha256.Size || !bytes.Equal(prior[:sha256.Size], digest(authority, prior[sha256.Size:])) {
			panic("invalid continuity snapshot")
		}
		if err := json.Unmarshal(prior[sha256.Size:], &state); err != nil || state == nil {
			panic("invalid continuity payload")
		}
	}
	rows, code := run(state)
	if code != "" {
		return prior, wire.Result{Code: code}
	}
	result := wire.Result{Code: "ok", Rows: rows}
	if rows != nil {
		return prior, result
	}
	payload, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return append(digest(authority, payload), payload...), result
}

func row(id string, values ...any) (map[string]string, string) {
	return map[string]string{id: columns(values...)}, ""
}

func columns(values ...any) string {
	fields := make([]string, len(values))
	for i, v := range values {
		fields[i] = fmt.Sprint(v)
		if fields[i] == "" {
			fields[i] = "-"
		}
	}
	return strings.Join(fields, ":")
}
