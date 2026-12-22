package main

import (
	"encoding/json"
	"fmt"
	"network/decision"
	"network/wire"
)

func main() { wire.Run(merchant, warehouse) }

// Each authority operates on a private copy. In particular, a declined
// hold rolls back the merchant's reservation of the return as well.
func restore(previous []byte, state any) {
	if len(previous) > 0 {
		if err := json.Unmarshal(previous, state); err != nil {
			panic(err)
		}
	}
}
func commit(previous []byte, state any, r wire.Result) ([]byte, wire.Result) {
	if r.Code != "ok" || r.Rows != nil {
		return previous, r
	}
	next, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return next, r
}

func answer(d decision.Code) wire.Result { return wire.Result{Code: string(d)} }
func row(id, format string, args ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: fmt.Sprintf(format, args...)}}
}
func optional(id string) string {
	if id == "" {
		return "-"
	}
	return id
}
