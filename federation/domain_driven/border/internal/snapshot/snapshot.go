// Package snapshot stores one authority's repository per commit. The schema
// tag is independent of the outer wire format and public projection version.
package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
)

func Store(schema string, repository any) []byte {
	data, err := json.Marshal(repository)
	if err != nil {
		panic(err)
	}
	body := append([]byte(schema+"\n"), data...)
	digest := sha256.Sum256(body)
	return append(body, digest[:]...)
}

func Restore(previous []byte, schema string, repository any) {
	if previous == nil {
		return
	}
	if len(previous) <= sha256.Size {
		panic("truncated border snapshot")
	}
	body := previous[:len(previous)-sha256.Size]
	digest := sha256.Sum256(body)
	prefix := []byte(schema + "\n")
	if !bytes.Equal(digest[:], previous[len(body):]) || !bytes.HasPrefix(body, prefix) {
		panic("invalid border snapshot")
	}
	if err := json.Unmarshal(body[len(prefix):], repository); err != nil {
		panic(err)
	}
}
