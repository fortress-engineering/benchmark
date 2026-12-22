// Package snapshot deals only with private payload integrity and encoding.
// The host owns transaction isolation, outer envelope versions and durability.
package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"

	"network/wire"
)

func digest(schema string, body []byte) []byte {
	h := sha256.New()
	h.Write([]byte(schema))
	h.Write(body)
	return h.Sum(nil)
}

// Run gives each command a fresh working copy. Preserve the input bytes
// verbatim for projections and rejections, including failures after contact.
func Run[T any](schema string, previous []byte, fresh func() *T, execute func(*T) wire.Result) ([]byte, wire.Result) {
	var state *T
	if previous == nil {
		state = fresh()
	} else {
		if len(previous) <= sha256.Size {
			panic("truncated snapshot")
		}
		body := previous[sha256.Size:]
		if !bytes.Equal(previous[:sha256.Size], digest(schema, body)) || json.Unmarshal(body, &state) != nil || state == nil {
			panic("corrupt snapshot")
		}
	}
	reply := execute(state)
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	body, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return append(digest(schema, body), body...), reply
}
