package main

import (
	"encoding/json"

	"pilot/internal/ledger"
	"pilot/internal/settlement"
	"pilot/wire"
)

func main() {
	wire.Run(handler)
}

func handler(previous []byte, c wire.Command, bank wire.Bank) ([]byte, wire.View) {
	book := ledger.New()
	if previous != nil {
		if err := json.Unmarshal(previous, book); err != nil {
			panic(err)
		}
	}
	request := settlement.Request{
		Op: c.Op, ID: c.ID, Key: c.Key, Units: c.Units, Total: c.Total,
	}
	code := settlement.Execute(book, request, bankAdapter{call: bank})
	state, err := json.Marshal(book)
	if err != nil {
		panic(err)
	}
	return state, project(book, code, c.Version)
}

func project(book *ledger.Ledger, code string, version int) wire.View {
	v := wire.View{
		Code: code, Period: book.Period, Net: book.Net,
		Remaining: make(map[string]int, len(book.Orders)),
	}
	for id, order := range book.Orders {
		v.Remaining[id] = order.Remaining()
	}
	if version == 1 {
		return v
	}
	v.Closed = book.Closed
	v.Credits = make(map[string]wire.Credit, len(book.Credits))
	for key, credit := range book.Credits {
		v.Credits[key] = wire.Credit{
			ID: credit.OrderID, Status: credit.Status,
			Units: credit.Units, Amount: credit.Amount,
			Posted: credit.Posted, Reversed: credit.Reversed,
		}
	}
	return v
}
