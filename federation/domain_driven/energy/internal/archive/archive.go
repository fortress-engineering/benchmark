// Package archive binds an opaque JSON payload to its authority, even when
// transported inside the legacy envelope. Only a nil payload is a fresh store.
package archive

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type image struct {
	Records json.RawMessage
	Digest  string
}

func checksum(authority string, records []byte) string {
	h := sha256.New()
	h.Write([]byte(authority))
	h.Write(records)
	return hex.EncodeToString(h.Sum(nil))
}

func Save(authority string, records any) []byte {
	data, err := json.Marshal(records)
	if err != nil {
		panic(err)
	}
	raw, err := json.Marshal(image{data, checksum(authority, data)})
	if err != nil {
		panic(err)
	}
	return raw
}

func Load(authority string, raw []byte, records any) {
	if raw == nil {
		return
	}
	var stored image
	if json.Unmarshal(raw, &stored) != nil || stored.Digest != checksum(authority, stored.Records) {
		panic("invalid " + authority + " archive")
	}
	if err := json.Unmarshal(stored.Records, records); err != nil {
		panic(err)
	}
}
