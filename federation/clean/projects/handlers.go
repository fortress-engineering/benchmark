// Package projects adapts the project delivery and fixed asset authorities
// to the network transport. Each invocation gets an isolated working copy.
package projects

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"network/group/projects/internal/application"
	"network/wire"
)

func Project(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return handle(previous, c, call, "project", application.NewPortfolio, projectCommand)
}

func Assets(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return handle(previous, c, call, "assets", application.NewRegister, assetCommand)
}

// Bind the private payload to the authority independently of the host
// envelope. Only a successful mutation replaces the original bytes.
func handle[T any](previous []byte, c wire.Command, call wire.Call, authority string, fresh func() T, execute func(*T, wire.Command, peers) wire.Result) ([]byte, wire.Result) {
	state := fresh()
	prefix := []byte(authority + "\n")
	if previous != nil {
		offset := len(prefix) + sha256.Size
		if len(previous) <= offset || !bytes.HasPrefix(previous, prefix) {
			panic("invalid authority snapshot")
		}
		body := previous[offset:]
		sum := sha256.Sum256(body)
		if !bytes.Equal(previous[len(prefix):offset], sum[:]) || json.Unmarshal(body, &state) != nil {
			panic("corrupt authority snapshot")
		}
	}
	reply := execute(&state, c, peers{call: call})
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	body, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(body)
	return append(append(prefix, sum[:]...), body...), reply
}

func result(reason string) wire.Result {
	if reason == "" {
		reason = "ok"
	}
	return wire.Result{Code: reason}
}

func row(id string, format string, values ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: fmt.Sprintf(format, values...)}}
}
