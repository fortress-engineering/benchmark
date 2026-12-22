package main

import (
	"errors"

	"pilot/settlement"
	"pilot/wire"
)

// The bank may commit even when its reply is lost. Leave the obligation
// pending until this adapter receives an explicit confirmation.
func confirmation(bank wire.Bank, verb string) settlement.Confirm {
	return func(key string, cents int) error {
		switch bank(verb, key, cents) {
		case "confirmed":
			return nil
		case "absent":
			return errors.New("unmatched")
		case "offline", "lost":
			return errors.New("deferred")
		case "mismatch":
			return errors.New("disputed")
		default:
			panic("unexpected bank response")
		}
	}
}
