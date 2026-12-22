// Package finance implements the charter and treasury authorities.
package finance

import (
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

// Only successful mutations replace a snapshot. In particular, a peer
// may have committed even when we return the original bytes on a lost reply.
func finish(previous []byte, state any, result wire.Result) ([]byte, wire.Result) {
	if result.Code != "ok" || result.Rows != nil {
		return previous, result
	}
	next, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return next, result
}

func status(code string) wire.Result { return wire.Result{Code: code} }

func rows(records map[string]string) wire.Result { return wire.Result{Code: "ok", Rows: records} }

func row(id string, fields ...any) wire.Result {
	return rows(map[string]string{id: columns(fields...)})
}

func columns(fields ...any) string {
	var b strings.Builder
	for i, field := range fields {
		if i > 0 {
			b.WriteByte(':')
		}
		if field == "" {
			b.WriteByte('-')
		} else {
			fmt.Fprint(&b, field)
		}
	}
	return b.String()
}

func positive(n int) bool { return n > 0 && n <= 1_000_000 }
func date(day int) bool   { return day >= 1 && day <= 365_000 }

func advance(today *int, day int) wire.Result {
	if day <= *today {
		return status("stale")
	}
	if !date(day) {
		return status("invalid")
	}
	*today = day
	return status("ok")
}
