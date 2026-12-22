// Package energy adapts independent metering and grid authorities to network/wire.
package energy

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"network/wire"
)

// Bind the opaque local payload to its service even under a legacy host.
// Only nil denotes a fresh store. Reads and rejected operations keep the
// original bytes, so migration cannot happen as a side effect of a query.
type snapshot struct {
	Digest string
	Data   json.RawMessage
}

func digest(service string, data []byte) string {
	h := sha256.New()
	h.Write([]byte(service))
	h.Write(data)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func restore(service string, previous []byte, store any) {
	if previous == nil {
		return
	}
	var snap snapshot
	if json.Unmarshal(previous, &snap) != nil || snap.Digest != digest(service, snap.Data) || json.Unmarshal(snap.Data, store) != nil {
		panic("invalid " + service + " payload")
	}
}

func encode(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

func commit(service string, previous []byte, store any, result wire.Result) ([]byte, wire.Result) {
	if result.Code != "ok" || result.Rows != nil {
		return previous, result
	}
	data := encode(store)
	return encode(snapshot{digest(service, data), data}), result
}

func reply(code string, rows map[string]string) wire.Result {
	if code != "" {
		return wire.Result{Code: code}
	}
	return wire.Result{Code: "ok", Rows: rows}
}

func mutation(code string) wire.Result { return reply(code, nil) }

func row(id string, format string, args ...any) wire.Result {
	return reply("", map[string]string{id: fmt.Sprintf(format, args...)})
}

func identifier(id string) string {
	if id == "" {
		return "-"
	}
	return id
}
