// Package reporting exposes the recognition and consolidation authorities.
// Each owns a separate snapshot. Only their published rows cross the boundary.
package reporting

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

var _ wire.Handler = Recognition
var _ wire.Handler = Consolidation

func Recognition(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	ledger := newRevenueLedger()
	return transact(previous, ledger, func() wire.Result {
		ledger.validateLayout()
		return ledger.handle(c, revenueSources{call})
	})
}

func Consolidation(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	office := newGroupOffice()
	return transact(previous, office, func() wire.Result {
		if office.Groups == nil || office.Members == nil || office.Packs == nil {
			panic("invalid consolidation snapshot")
		}
		return office.handle(c, groupSources{call})
	})
}

// The host handles atomic installation. A handler owns one detached copy,
// and returns the original bytes verbatim on every read and failed decision.
// Bind the payload to its context even when the host uses the old envelope.
func transact(previous []byte, root any, dispatch func() wire.Result) ([]byte, wire.Result) {
	digest := func(data []byte) []byte {
		h := sha256.New()
		fmt.Fprintf(h, "%T/", root)
		h.Write(data)
		return h.Sum(nil)
	}
	if previous != nil {
		split := len(previous) - sha256.Size
		if split <= 0 || !bytes.Equal(previous[split:], digest(previous[:split])) {
			panic("invalid reporting snapshot")
		}
		if err := json.Unmarshal(previous[:split], root); err != nil {
			panic(err)
		}
	}
	result := dispatch()
	if result.Code != "ok" || result.Rows != nil {
		return previous, result
	}
	data, err := json.Marshal(root)
	if err != nil {
		panic(err)
	}
	return append(data, digest(data)...), result
}

func decision(reason string) wire.Result {
	if reason == "" {
		reason = "ok"
	}
	return wire.Result{Code: reason}
}

func projection(rows map[string]string) wire.Result {
	return wire.Result{Code: "ok", Rows: rows}
}

func fields(parts ...any) string {
	values := make([]string, len(parts))
	for i, p := range parts {
		values[i] = fmt.Sprint(p)
		if values[i] == "" {
			values[i] = "-"
		}
	}
	return strings.Join(values, ":")
}

func row(id string, parts ...any) wire.Result {
	return projection(map[string]string{id: fields(parts...)})
}
