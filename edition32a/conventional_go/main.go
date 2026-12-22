package main

import (
	"encoding/json"

	"pilot/wire"
)

func main() {
	wire.Run(handle)
}

func handle(previous []byte, c wire.Command, bank wire.Bank) ([]byte, wire.View) {
	l := newLedger()
	if previous != nil {
		if err := json.Unmarshal(previous, l); err != nil {
			// Never replace an unreadable merchant ledger with an empty one.
			panic(err)
		}
	}

	code := l.apply(c, bankAdapter{call: bank})
	next, err := json.Marshal(l)
	if err != nil {
		panic(err)
	}
	return next, l.view(code, c.Version)
}

func (l *ledger) view(code string, version int) wire.View {
	v := wire.View{
		Code:      code,
		Period:    l.Period,
		Net:       l.Net,
		Remaining: make(map[string]int, len(l.Orders)),
	}
	for id, o := range l.Orders {
		v.Remaining[id] = o.Units - o.Granted
	}
	if version != 1 {
		v.Closed = l.Closed
		v.Credits = l.Credits
	}
	return v
}
