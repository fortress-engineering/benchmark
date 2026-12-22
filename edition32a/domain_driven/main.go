package main

import (
	"encoding/json"

	"pilot/returns"
	"pilot/settlement"
	"pilot/wire"
)

func main() {
	wire.Run(handler)
}

func handler(previous []byte, c wire.Command, bank wire.Bank) ([]byte, wire.View) {
	m := merchant{Returns: returns.NewRegister(), Payments: settlement.NewBook()}
	if previous != nil {
		if err := json.Unmarshal(previous, &m); err != nil {
			panic(err)
		}
	}
	code := "ok"
	if err := m.apply(c, bank); err != nil {
		code = err.Error()
	}
	snapshot, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return snapshot, m.view(code, c.Version)
}
