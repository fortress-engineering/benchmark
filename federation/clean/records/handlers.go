// Package records binds filing and disclosure to the command transport.
// Each authority opens one private snapshot per invocation.
package records

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"network/group/records/internal/disclosure"
	"network/group/records/internal/filing"
	"network/wire"
)

func Filing(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	book := filing.NewBook()
	return transact("filing", previous, book, func() wire.Result {
		return fileCommand(filing.Service{Book: book, Peers: filingPeers{client{call}}}, c)
	})
}

func Disclosure(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	archive := disclosure.NewArchive()
	return transact("disclosure", previous, archive, func() wire.Result {
		return disclosureCommand(disclosure.Service{Archive: archive, Peers: disclosurePeers{client{call}}}, c)
	})
}

// Bind each snapshot to its authority independently of the host envelope.
// Failed operations and projections preserve even the original encoding.
func digest(authority string, body []byte) []byte {
	hash := sha256.New()
	hash.Write([]byte(authority))
	hash.Write(body)
	return hash.Sum(nil)
}

func transact(authority string, previous []byte, state any, run func() wire.Result) ([]byte, wire.Result) {
	if previous != nil {
		if len(previous) <= sha256.Size {
			return previous, result("corrupt")
		}
		body := previous[sha256.Size:]
		if !bytes.Equal(previous[:sha256.Size], digest(authority, body)) || json.Unmarshal(body, state) != nil {
			return previous, result("corrupt")
		}
	}
	reply := run()
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	body, err := json.Marshal(state)
	if err != nil {
		return previous, result("corrupt")
	}
	return append(digest(authority, body), body...), reply
}

func result(failure string) wire.Result {
	if failure == "" {
		return wire.Result{Code: "ok"}
	}
	return wire.Result{Code: failure}
}

func rows(data map[string]string) wire.Result {
	return wire.Result{Code: "ok", Rows: data}
}

func row(id string, fields ...any) wire.Result {
	return rows(map[string]string{id: format(fields...)})
}

func format(fields ...any) string {
	parts := make([]string, len(fields))
	for i, field := range fields {
		parts[i] = fmt.Sprint(field)
		if parts[i] == "" {
			parts[i] = "-"
		}
	}
	return strings.Join(parts, ":")
}
