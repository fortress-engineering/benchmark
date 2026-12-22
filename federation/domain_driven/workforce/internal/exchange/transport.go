// Package exchange owns the command transaction and wire formatting only.
package exchange

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

type Rows = map[string]string

type Authority interface {
	Execute(wire.Command, wire.Call) (Rows, string)
}

func checksum(service string, payload []byte) []byte {
	digest := sha256.New()
	digest.Write([]byte(service + "/1/"))
	digest.Write(payload)
	return digest.Sum(nil)
}

// Handle discards working state on a rejection or projection. A service-specific
// digest also detects crossed payloads under the host's legacy outer format.
func Handle(service string, a Authority, prior []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	if prior != nil {
		if len(prior) <= sha256.Size {
			panic("truncated workforce snapshot")
		}
		payload := prior[sha256.Size:]
		if !bytes.Equal(checksum(service, payload), prior[:sha256.Size]) {
			panic("invalid workforce snapshot")
		}
		if err := json.Unmarshal(payload, a); err != nil {
			panic(err)
		}
	}
	rows, code := a.Execute(c, call)
	if code != "" {
		return prior, wire.Result{Code: code}
	}
	result := wire.Result{Code: "ok", Rows: rows}
	if rows != nil {
		return prior, result
	}
	payload, err := json.Marshal(a)
	if err != nil {
		panic(err)
	}
	return append(checksum(service, payload), payload...), result
}

func FieldList(fields ...any) string {
	var b strings.Builder
	for i, v := range fields {
		if i != 0 {
			b.WriteByte(':')
		}
		if v == "" {
			b.WriteByte('-')
		} else {
			fmt.Fprint(&b, v)
		}
	}
	return b.String()
}

func One(id string, fields ...any) (Rows, string) {
	return Rows{id: FieldList(fields...)}, ""
}

func Request(call wire.Call, service string, c wire.Command) (Rows, string) {
	r := call(service, c)
	switch r.Code {
	case "offline", "lost":
		return nil, "deferred"
	case "ok":
		return r.Rows, ""
	default:
		return nil, r.Code
	}
}

func Read(call wire.Call, service, op, id string, size int) ([]string, string) {
	rows, code := Request(call, service, wire.Command{Op: op, ID: id})
	if code != "" {
		return nil, code
	}
	fields := strings.Split(rows[id], ":")
	if len(rows) != 1 || len(fields) != size {
		return nil, "disputed"
	}
	return fields, ""
}
