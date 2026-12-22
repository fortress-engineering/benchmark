package border

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"

	"network/wire"
)

// Bind each business payload to its authority, including under legacy envelopes
// whose outer checksum covers only the opaque payload.
func load[T any](previous []byte, authority string, fresh func() *T) *T {
	if previous == nil {
		return fresh()
	}
	if len(previous) <= sha256.Size {
		panic("short border snapshot")
	}
	payload := previous[sha256.Size:]
	sum := sha256.Sum256(append([]byte(authority), payload...))
	if !bytes.Equal(previous[:sha256.Size], sum[:]) {
		panic("invalid border snapshot")
	}
	var state *T
	if err := json.Unmarshal(payload, &state); err != nil || state == nil {
		panic("invalid border data")
	}
	return state
}

func commit(previous []byte, authority string, state any, failure string) ([]byte, wire.Result) {
	if failure != "" {
		return previous, wire.Result{Code: failure}
	}
	payload, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(append([]byte(authority), payload...))
	return append(sum[:], payload...), wire.Result{Code: "ok"}
}
