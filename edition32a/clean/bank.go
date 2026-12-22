package main

import (
	"pilot/internal/settlement"
	"pilot/wire"
)

type bankAdapter struct {
	call wire.Bank
}

func (b bankAdapter) Send(key string, amount int) settlement.Result {
	return bankResult(b.call("send", key, amount))
}

func (b bankAdapter) Lookup(key string, amount int) settlement.Result {
	return bankResult(b.call("reconcile", key, amount))
}

func bankResult(reply string) settlement.Result {
	switch reply {
	case "confirmed":
		return settlement.Confirmed
	case "absent":
		return settlement.Absent
	case "mismatch":
		return settlement.Mismatch
	default:
		// Both "offline" and "lost" leave the outcome uncertain.
		return settlement.Uncertain
	}
}
