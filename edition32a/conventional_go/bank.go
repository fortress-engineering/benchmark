package main

import "pilot/wire"

type bankAdapter struct {
	call wire.Bank
}

// A lost reply may hide a successful transfer. Leave retries to later commands.
func (b bankAdapter) settle(verb, key string, amount int) string {
	switch b.call(verb, key, amount) {
	case "confirmed":
		return "ok"
	case "absent":
		return "unmatched"
	case "offline", "lost":
		return "deferred"
	case "mismatch":
		return "disputed"
	default:
		panic("unexpected bank reply")
	}
}
