// Package projects implements the project delivery and fixed asset authorities.
// Their only exchange of business data is a certificate read through wire.
package projects

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

// The transport verifies the outer checksum. Each handler checks the shape
// of its own payload and mutates only its private decoded copy.
func finish(previous []byte, state any, result wire.Result) ([]byte, wire.Result) {
	if result.Code != "ok" || result.Rows != nil {
		return previous, result
	}
	data, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return data, result
}

func code(name string) wire.Result { return wire.Result{Code: name} }

func row(id, value string) wire.Result {
	return rows(map[string]string{id: value})
}

func rows(values map[string]string) wire.Result {
	return wire.Result{Code: "ok", Rows: values}
}

func peer(call wire.Call, service string, request wire.Command) wire.Result {
	result := call(service, request)
	if result.Code == "offline" || result.Code == "lost" {
		return code("deferred")
	}
	return result
}

func fact(call wire.Call, service, operation, id string, width int) ([]string, wire.Result) {
	result := peer(call, service, wire.Command{Op: operation, ID: id})
	if result.Code != "ok" {
		return nil, result
	}
	fields := strings.Split(result.Rows[id], ":")
	if len(fields) != width {
		panic(fmt.Sprintf("malformed %s.%s reply", service, operation))
	}
	return fields, result
}

func number(field string) int {
	n, err := strconv.Atoi(field)
	if err != nil {
		panic(err)
	}
	return n
}
