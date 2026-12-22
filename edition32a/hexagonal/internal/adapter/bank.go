package adapter

import (
	"pilot/internal/settlement"
	"pilot/wire"
)

type Bank struct {
	Call wire.Bank
}

func (b Bank) Send(key string, cents int) settlement.Reply {
	return reply(b.Call("send", key, cents))
}

func (b Bank) Lookup(key string, cents int) settlement.Reply {
	return reply(b.Call("reconcile", key, cents))
}

func reply(value string) settlement.Reply {
	switch value {
	case "confirmed":
		return settlement.Confirmed
	case "absent":
		return settlement.Absent
	case "mismatch":
		return settlement.Mismatch
	default:
		// Both offline and lost leave the bank outcome unverified.
		return settlement.Uncertain
	}
}
