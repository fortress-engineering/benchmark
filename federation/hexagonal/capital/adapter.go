// Package capital adapts the network host to independent financing and
// reconciliation use cases. The host supplies one isolated payload per call.
package capital

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

// State is detached on entry. Reads and failed mutations return the precise
// original bytes, even if a peer has already committed its own decision.
func handle[T any](previous []byte, schema string, fresh func() *T, run func(*T) wire.Result) ([]byte, wire.Result) {
	state := fresh()
	if previous != nil {
		body, ok := bytes.CutPrefix(previous, []byte(schema))
		if !ok || len(body) <= sha256.Size {
			panic("invalid capital snapshot")
		}
		digest := sha256.Sum256(body[sha256.Size:])
		if !bytes.Equal(digest[:], body[:sha256.Size]) {
			panic("damaged capital snapshot")
		}
		if err := json.Unmarshal(body[sha256.Size:], &state); err != nil || state == nil {
			panic("invalid capital records")
		}
	}
	result := run(state)
	if result.Code != "ok" || result.Rows != nil {
		return previous, result
	}
	data, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	digest := sha256.Sum256(data)
	return append(append([]byte(schema), digest[:]...), data...), result
}

func reply(failure string) wire.Result {
	if failure == "" {
		return wire.Result{Code: "ok"}
	}
	return wire.Result{Code: failure}
}

func row(values ...any) string {
	fields := make([]string, len(values))
	for i, value := range values {
		fields[i] = fmt.Sprint(value)
		if fields[i] == "" {
			fields[i] = "-"
		}
	}
	return strings.Join(fields, ":")
}

func one(id string, values ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: row(values...)}}
}

type peers struct{ call wire.Call }

func (p peers) request(service string, c wire.Command) (map[string]string, string) {
	r := p.call(service, c)
	switch r.Code {
	case "offline", "lost":
		return nil, "deferred"
	case "ok":
		return r.Rows, ""
	default:
		if r.Code == "" {
			panic("empty peer status")
		}
		return nil, r.Code
	}
}

func (p peers) read(service, op, id string, width int) ([]string, string) {
	rows, err := p.request(service, wire.Command{Op: op, ID: id})
	if err != "" {
		return nil, err
	}
	fields := strings.Split(rows[id], ":")
	if len(fields) != width {
		panic("invalid peer projection")
	}
	return fields, ""
}

func number(field string) int64 {
	n, err := strconv.ParseInt(field, 10, 64)
	if err != nil {
		panic(err)
	}
	return n
}

func identifier(field string) string {
	if field == "-" {
		return ""
	}
	return field
}
