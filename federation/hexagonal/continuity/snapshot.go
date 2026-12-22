// Package continuity connects the independent outage and cover applications to wire.
package continuity

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"network/wire"
)

// The host owns the transaction. Decode a detached working copy and replace the
// opaque payload only on a successful mutation. Bind each encoding to its service.
func snapshot[T any](schema string, previous []byte, fresh func() *T, run func(*T) (map[string]string, string)) ([]byte, wire.Result) {
	state := fresh()
	if previous != nil {
		if len(previous) <= sha256.Size {
			panic("truncated continuity snapshot")
		}
		body := previous[sha256.Size:]
		digest := sha256.Sum256(append([]byte(schema), body...))
		if !bytes.Equal(previous[:sha256.Size], digest[:]) {
			panic("invalid continuity snapshot")
		}
		if err := json.Unmarshal(body, &state); err != nil || state == nil {
			panic("invalid continuity record")
		}
	}
	rows, code := run(state)
	if code != "" {
		return previous, wire.Result{Code: code}
	}
	if rows != nil {
		return previous, wire.Result{Code: "ok", Rows: rows}
	}
	body, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	digest := sha256.Sum256(append([]byte(schema), body...))
	return append(digest[:], body...), wire.Result{Code: "ok"}
}

func row(id, format string, values ...any) (map[string]string, string) {
	return map[string]string{id: fmt.Sprintf(format, values...)}, ""
}

func optional(id string) string {
	if id == "" {
		return "-"
	}
	return id
}
