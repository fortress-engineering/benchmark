// Package reporting binds the revenue and consolidation use cases to network
// handlers. Each handler starts with an isolated snapshot and returns the
// original bytes on a read or failed transaction.
package reporting

import (
	"fmt"
	"strings"

	"network/group/reporting/domain"
	"network/group/reporting/usecase"
	"network/wire"
)

func Recognition(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	j := loadJournal(previous)
	if j == nil {
		return previous, wire.Result{Code: "corrupt"}
	}
	r := usecase.Recognition{Journal: j, Sources: peers{call}}
	reply := recognitionCommand(r, c)
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	return saveJournal(j), reply
}

func Consolidation(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	register := loadRegister(previous)
	if register == nil {
		return previous, wire.Result{Code: "corrupt"}
	}
	group := usecase.Consolidation{Register: register, Sources: peers{call}}
	reply := groupCommand(group, c)
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	return encode("consolidation", register), reply
}

func result(err domain.Failure) wire.Result {
	if err != "" {
		return wire.Result{Code: string(err)}
	}
	return wire.Result{Code: "ok"}
}

func fields(values ...any) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = fmt.Sprint(value)
		if parts[i] == "" {
			parts[i] = "-"
		}
	}
	return strings.Join(parts, ":")
}

func rows(data map[string]string) wire.Result { return wire.Result{Code: "ok", Rows: data} }
func row(key string, values ...any) wire.Result {
	return rows(map[string]string{key: fields(values...)})
}
