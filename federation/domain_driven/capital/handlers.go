// Package capital hosts two independently persisted bounded contexts.
// Neither context has access to the other's aggregate or repository.
package capital

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"

	"network/group/capital/internal/factoring"
	"network/group/capital/internal/reconciliation"
	"network/wire"
)

func Factor(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	book := factoring.NewBook()
	return transact("factor/1", previous, book, func() wire.Result { return book.Execute(c, call) })
}

func Control(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	register := reconciliation.NewRegister()
	return transact("control/1", previous, register, func() wire.Result { return register.Execute(c, call) })
}

// A private snapshot belongs to one invocation. Only successful writes can
// replace it. Bind the inner encoding to the authority independently of the
// hosting envelope so a damaged or misrouted payload never opens as fresh.
func transact(schema string, previous []byte, state any, run func() wire.Result) ([]byte, wire.Result) {
	digest := func(data []byte) []byte {
		h := sha256.New()
		h.Write([]byte(schema))
		h.Write(data)
		return h.Sum(nil)
	}
	if previous != nil {
		if len(previous) <= sha256.Size || !bytes.Equal(previous[:sha256.Size], digest(previous[sha256.Size:])) {
			panic("invalid " + schema + " payload")
		}
		if err := json.Unmarshal(previous[sha256.Size:], state); err != nil {
			panic(err)
		}
	}
	reply := run()
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	data, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	return append(digest(data), data...), reply
}
