// Package projects connects the independent delivery and capital accounts
// to the network. Each invocation rehydrates one authority's snapshot.
package projects

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"network/wire"
	"strconv"
	"strings"
)

func digest(service string, body []byte) []byte {
	h := sha256.New()
	h.Write([]byte(service))
	h.Write(body)
	return h.Sum(nil)
}

func transact[T any](service string, prior []byte, fresh func() T, run func(*T) wire.Result) ([]byte, wire.Result) {
	var state T
	if prior == nil {
		state = fresh()
	} else {
		if len(prior) <= sha256.Size || !bytes.Equal(prior[:sha256.Size], digest(service, prior[sha256.Size:])) {
			panic("invalid " + service + " payload")
		}
		if err := json.Unmarshal(prior[sha256.Size:], &state); err != nil {
			panic(err)
		}
	}
	reply := run(&state)
	if reply.Code != "ok" || reply.Rows != nil {
		return prior, reply
	}
	body, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return append(digest(service, body), body...), reply
}

func result(code string) wire.Result       { return wire.Result{Code: code} }
func rows(m map[string]string) wire.Result { return wire.Result{Code: "ok", Rows: m} }
func row(id string, fields ...any) wire.Result {
	values := make([]string, len(fields))
	for i, x := range fields {
		values[i] = fmt.Sprint(x)
		if values[i] == "" {
			values[i] = "-"
		}
	}
	return rows(map[string]string{id: strings.Join(values, ":")})
}

// Only the adapters interpret the positional fields of a peer projection.
type peers struct {
	call    wire.Call
	failure *wire.Result
}

func (p *peers) request(to string, c wire.Command) wire.Result {
	reply := p.call(to, c)
	switch reply.Code {
	case "offline", "lost":
		reply = result("deferred")
	case "ok":
		return reply
	}
	p.failure = &reply
	return reply
}

func (p *peers) read(service, op, id string, width int) ([]string, string) {
	reply := p.request(service, wire.Command{Op: op, ID: id})
	if reply.Code != "ok" {
		return nil, reply.Code
	}
	fields := strings.Split(reply.Rows[id], ":")
	if len(fields) != width {
		return nil, "invalid"
	}
	return fields, "ok"
}

func (p *peers) procure(service, id, actor, mandate string) func(string, int) string {
	return func(unit string, amount int) string {
		return p.request("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Actor: actor, Site: unit, Key: service, Kind: "procure", Amount: amount}).Code
	}
}

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		panic("malformed numeric peer projection")
	}
	return n
}
