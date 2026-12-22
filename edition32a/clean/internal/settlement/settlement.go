// Package settlement coordinates merchant commands and external payments.
package settlement

import "pilot/internal/ledger"

type Request struct {
	Op, ID, Key  string
	Units, Total int
}

type Result int

const (
	Uncertain Result = iota
	Confirmed
	Absent
	Mismatch
)

// Bank identifies a transfer by its immutable credit key and amount.
// Send is idempotent. Lookup only observes the existing transfer.
type Bank interface {
	Send(key string, amount int) Result
	Lookup(key string, amount int) Result
}

func Execute(book *ledger.Ledger, r Request, bank Bank) string {
	switch r.Op {
	case "import":
		return book.Import(r.ID, r.Units, r.Total)
	case "grant":
		return book.Grant(r.Key, r.ID, r.Units)
	case "send":
		return settle(book, r.Key, bank.Send)
	case "reconcile":
		return settle(book, r.Key, bank.Lookup)
	case "reverse":
		return book.Reverse(r.Key)
	case "close":
		book.Close()
		return "ok"
	case "report":
		return "ok"
	default:
		return "unknown"
	}
}

func settle(book *ledger.Ledger, key string, contact func(string, int) Result) string {
	credit, exists := book.Credits[key]
	if !exists {
		return "missing"
	}
	if credit.Status != ledger.Pending {
		return "ok"
	}
	// A lost reply may hide a completed transfer. Keep the original pending
	// credit intact until a later command can establish confirmation.
	switch contact(key, credit.Amount) {
	case Confirmed:
		return book.Confirm(key)
	case Absent:
		return "unmatched"
	case Mismatch:
		return "disputed"
	default:
		return "deferred"
	}
}
