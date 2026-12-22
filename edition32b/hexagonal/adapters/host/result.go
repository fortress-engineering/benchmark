package host

import (
	"fmt"
	"strings"

	"network/application"
	"network/wire"
)

func reply(status application.Status) wire.Result { return wire.Result{Code: string(status)} }

func row(key string, fields ...any) wire.Result {
	values := make([]string, len(fields))
	for n, field := range fields {
		values[n] = fmt.Sprint(field)
		if values[n] == "" {
			values[n] = "-"
		}
	}
	return wire.Result{Code: "ok", Rows: map[string]string{key: strings.Join(values, ":")}}
}
