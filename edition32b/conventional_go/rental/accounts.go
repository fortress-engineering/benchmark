package rental

import (
	"fmt"

	"network/wire"
)

type renter struct {
	Buyer                      string
	Insurance, Ceiling, Escrow int
}

type movement struct {
	Renter string
	Delta  int
}

const maxDeposit = 10_000_000_000

func (r *registry) register(c wire.Command, call wire.Call) wire.Result {
	if r.Renters[c.ID] != nil {
		return result("duplicate")
	}
	for _, account := range r.Renters {
		if account.Buyer == c.Ref {
			return result("duplicate")
		}
	}
	if c.Amount <= 0 || c.Amount > maxDeposit || c.Day < r.Today || c.Day > lastDay {
		return result("invalid")
	}
	if reply := checkCredit(call, c.Ref); reply.Code != "ok" {
		return reply
	}
	r.Renters[c.ID] = &renter{Buyer: c.Ref, Insurance: c.Day, Ceiling: c.Amount}
	return result("ok")
}

func (r *registry) account(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "renter":
		return r.register(c, call)
	case "deposit", "withdraw":
		return r.moveEscrow(c)
	}
	account := r.Renters[c.ID]
	if account == nil {
		return result("missing")
	}
	switch c.Op {
	case "insure":
		if c.Day <= account.Insurance || c.Day > lastDay {
			return result("invalid")
		}
		account.Insurance = c.Day
		return result("ok")
	case "wallet":
		held, owed := r.balances(c.ID)
		return row(c.ID, account.Buyer, account.Insurance, account.Ceiling, account.Escrow, held, account.Escrow-held, owed)
	default:
		rows := make(map[string]string)
		for id, b := range r.Bookings {
			if b.Renter == c.ID && b.Invoice != nil && b.Invoice.owed() > 0 {
				rows[id] = fmt.Sprintf("%d:%d", b.Invoice.owed(), r.Today-b.Returned)
			}
		}
		return wire.Result{Code: "ok", Rows: rows}
	}
}

// The booking ledger is authoritative for open holds and outstanding debt.
func (r *registry) balances(id string) (held, owed int) {
	for _, b := range r.Bookings {
		if b.Renter != id {
			continue
		}
		switch b.Status {
		case "reserved", "out", "returned":
			held += b.Security
		case "assessed":
			owed += b.Invoice.owed()
		}
	}
	return held, owed
}

func (r *registry) moveEscrow(c wire.Command) wire.Result {
	if _, used := r.Movements[c.ID]; used {
		return result("duplicate")
	}
	account := r.Renters[c.Ref]
	if account == nil {
		return result("missing")
	}
	if c.Amount <= 0 || c.Amount > maxDeposit {
		return result("invalid")
	}
	delta := c.Amount
	if c.Op == "deposit" {
		if account.Escrow+delta > account.Ceiling {
			return result("limit")
		}
	} else {
		held, _ := r.balances(c.Ref)
		if delta > account.Escrow-held {
			return result("funds")
		}
		delta = -delta
	}
	account.Escrow += delta
	r.Movements[c.ID] = movement{Renter: c.Ref, Delta: delta}
	return result("ok")
}
