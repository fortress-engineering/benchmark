// Package records binds independent filing and disclosure applications to wire.
package records

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"network/wire"
)

// Each command runs on a private aggregate. Only a successful mutation
// replaces the durable bytes. Bind the inner snapshot to its authority
// even if the host switches outer storage formats.
func handle[T any](name string, previous []byte, fresh func() T, run func(*T) wire.Result) ([]byte, wire.Result) {
	var state T
	if previous == nil {
		state = fresh()
	} else {
		if len(previous) <= sha256.Size {
			return previous, reject("corrupt")
		}
		body := previous[sha256.Size:]
		if !bytes.Equal(previous[:sha256.Size], digest(name, body)) || json.Unmarshal(body, &state) != nil {
			return previous, reject("corrupt")
		}
	}
	r := run(&state)
	if r.Code != "ok" || r.Rows != nil {
		return previous, r
	}
	body, err := json.Marshal(state)
	if err != nil {
		return previous, reject("corrupt")
	}
	return append(digest(name, body), body...), r
}

func digest(authority string, body []byte) []byte {
	hash := sha256.New()
	hash.Write([]byte(authority))
	hash.Write(body)
	return hash.Sum(nil)
}

func reject(code string) wire.Result { return wire.Result{Code: code} }

func changed(failure string) wire.Result {
	if failure != "" {
		return reject(failure)
	}
	return wire.Result{Code: "ok"}
}

func rows(data map[string]string) wire.Result { return wire.Result{Code: "ok", Rows: data} }

func single(id, format string, fields ...any) wire.Result {
	return rows(map[string]string{id: fmt.Sprintf(format, fields...)})
}

func optional(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
