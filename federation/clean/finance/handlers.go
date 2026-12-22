// Package finance adapts independent charter and treasury transactions to the
// network transport. The host owns admission, exclusive locks and replacement
// of the returned snapshot.
package finance

import (
	"fmt"
	"strings"

	"network/group/finance/domain"
	"network/group/finance/usecase"
	"network/wire"
)

// Charter has no outgoing dependencies.
func Charter(previous []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
	r := loadRegistry(previous)
	if r == nil {
		return previous, wire.Result{Code: "corrupt"}
	}
	result := charterCommand(r, c)
	if result.Code != "ok" || result.Rows != nil {
		return previous, result
	}
	return saveRegistry(r), result
}

// Treasury binds both outbound application ports to this request's transport.
func Treasury(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	l := loadLedger(previous)
	if l == nil {
		return previous, wire.Result{Code: "corrupt"}
	}
	gateway := peers{call: call}
	t := usecase.Treasury{Ledger: l, Directory: gateway, Clearing: gateway}
	result := treasuryCommand(t, c)
	if result.Code != "ok" || result.Rows != nil {
		return previous, result
	}
	return encode("treasury", l), result
}

func outcome(err domain.Failure) wire.Result {
	if err != "" {
		return wire.Result{Code: string(err)}
	}
	return wire.Result{Code: "ok"}
}

func value(fields ...any) string {
	parts := make([]string, len(fields))
	for i, v := range fields {
		parts[i] = fmt.Sprint(v)
		if parts[i] == "" {
			parts[i] = "-"
		}
	}
	return strings.Join(parts, ":")
}

func row(key string, fields ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{key: value(fields...)}}
}
