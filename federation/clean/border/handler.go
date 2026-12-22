// Package border adapts the independent Customs and Transit applications
// to the network command, projection and snapshot protocols.
package border

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"network/group/border/internal/customs"
	"network/group/border/internal/transit"
	"network/wire"
)

func Customs(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	state := customs.New()
	restore(previous, "customs", state)
	office := customs.Office{Register: state, Partners: gateway{call}}
	result := customsRequest(office, c)
	return respond(previous, "customs", state, result)
}

func Transit(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	state := transit.New()
	restore(previous, "transit", state)
	control := transit.Control{Registry: state, Partners: gateway{call}}
	result := transitRequest(control, c)
	return respond(previous, "transit", state, result)
}

// Bind the inner payload to its authority even under a legacy envelope.
func digest(authority string, data []byte) []byte {
	h := sha256.New()
	h.Write([]byte(authority))
	h.Write(data)
	return h.Sum(nil)
}

func restore(previous []byte, authority string, state any) {
	if previous == nil {
		return
	}
	if len(previous) <= sha256.Size || !bytes.Equal(previous[:sha256.Size], digest(authority, previous[sha256.Size:])) {
		panic("invalid " + authority + " snapshot")
	}
	if err := json.Unmarshal(previous[sha256.Size:], state); err != nil {
		panic(err)
	}
}

func respond(previous []byte, authority string, state any, r wire.Result) ([]byte, wire.Result) {
	if r.Code != "ok" || r.Rows != nil {
		return previous, r
	}
	data, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return append(digest(authority, data), data...), r
}

func status(code string) wire.Result {
	if code == "" {
		code = "ok"
	}
	return wire.Result{Code: code}
}

func row(fields ...any) string {
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = fmt.Sprint(f)
		if parts[i] == "" {
			parts[i] = "-"
		}
	}
	return strings.Join(parts, ":")
}

func one(id string, fields ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: row(fields...)}}
}
