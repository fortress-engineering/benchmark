// Package records binds two independent authorities to the network host.
package records

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"

	"network/group/records/disclosure"
	"network/group/records/filing"
	"network/wire"
)

func Filing(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	register := filing.NewRegister()
	return run("filing", previous, register, c, call)
}

func Disclosure(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	archive := disclosure.NewArchive()
	return run("disclosure", previous, archive, c, call)
}

type authority interface {
	Execute(wire.Command, wire.Call) wire.Result
}

// Bind each private snapshot to its context even in a legacy host envelope.
// Commands always operate on a fresh copy. A projection cannot rewrite it.
func run(name string, previous []byte, a authority, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	digest := sha256.New()
	digest.Write([]byte(name))
	if previous != nil {
		if len(previous) <= sha256.Size {
			return previous, wire.Result{Code: "corrupt"}
		}
		body := previous[sha256.Size:]
		digest.Write(body)
		if !bytes.Equal(previous[:sha256.Size], digest.Sum(nil)) || json.Unmarshal(body, a) != nil {
			return previous, wire.Result{Code: "corrupt"}
		}
		digest.Reset()
		digest.Write([]byte(name))
	}
	result := a.Execute(c, call)
	if result.Code != "ok" || result.Rows != nil {
		return previous, result
	}
	body, err := json.Marshal(a)
	if err != nil {
		return previous, wire.Result{Code: "corrupt"}
	}
	digest.Write(body)
	return append(digest.Sum(nil), body...), result
}
