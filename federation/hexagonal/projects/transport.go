// Package projects connects the delivery and capital applications to the
// network. Only these adapters know the host snapshot and command protocol.
package projects

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"network/wire"
)

func checksum(authority string, payload []byte) []byte {
	digest := sha256.New()
	digest.Write([]byte(authority))
	digest.Write(payload)
	return digest.Sum(nil)
}

// Bind the inner payload to its authority independently of host envelope
// upgrades. Decode a private copy per invocation and publish only mutations.
func transact[T any](authority string, previous []byte, fresh func() *T, apply func(*T) wire.Result) ([]byte, wire.Result) {
	var state *T
	if previous == nil {
		state = fresh()
	} else {
		if len(previous) <= sha256.Size {
			panic("truncated " + authority)
		}
		payload := previous[sha256.Size:]
		if !bytes.Equal(previous[:sha256.Size], checksum(authority, payload)) {
			panic("invalid " + authority + " snapshot")
		}
		if err := json.Unmarshal(payload, &state); err != nil || state == nil {
			panic("invalid " + authority + " data")
		}
	}
	reply := apply(state)
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	payload, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return append(checksum(authority, payload), payload...), reply
}

func result(code string) wire.Result       { return wire.Result{Code: code} }
func rows(m map[string]string) wire.Result { return wire.Result{Code: "ok", Rows: m} }
func row(id, format string, fields ...any) wire.Result {
	return rows(map[string]string{id: fmt.Sprintf(format, fields...)})
}
