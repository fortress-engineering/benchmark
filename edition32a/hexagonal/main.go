package main

import (
	"pilot/internal/adapter"
	"pilot/internal/settlement"
	"pilot/wire"
)

func main() {
	wire.Run(handler)
}

func handler(previous []byte, c wire.Command, bank wire.Bank) ([]byte, wire.View) {
	store := &adapter.Snapshot{Data: previous}
	execute := settlement.New(store, adapter.Bank{Call: bank})
	view := adapter.Handle(execute, c)
	return store.Data, view
}
