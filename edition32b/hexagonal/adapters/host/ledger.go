package host

import (
	"network/application"
	"network/ledger"
	"network/wire"
)

func Ledger(store application.Repository[ledger.Books], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "allowance", "detail", "preview", "split", "source", "status", "trial", "historical", "income", "chain":
		return ledgerView(store.Load(), c)
	}
	return reply(application.Update(store, func(b *ledger.Books) application.Status {
		switch c.Op {
		case "group":
			return b.Group(c.ID, c.Ref, c.Kind)
		case "account":
			return b.Account(c.ID, c.Ref)
		case "freeze", "restore":
			return b.SetFrozen(c.ID, c.Op == "freeze")
		case "center":
			return b.Center(c.ID, c.Actor)
		case "grant":
			return b.Grant(c.ID, c.Ref, c.Kind, c.Day)
		case "revoke":
			return b.Revoke(c.ID)
		case "budget":
			return b.Budget(c.ID, c.Actor, c.Day, c.Amount)
		case "journal":
			return b.Journal(c.ID, c.Ref, c.Actor, c.Day)
		case "line":
			return b.Line(c.ID, c.Ref, c.Key, c.Amount)
		case "redact":
			return b.Redact(c.ID)
		case "weights":
			return b.Weight(c.ID, c.Ref, c.Key, c.Units)
		case "distribute":
			return b.Distribute(c.ID, c.Ref, c.Key, c.Amount)
		case "void":
			return b.Void(c.ID, c.Actor)
		case "submit":
			return b.Submit(c.ID, c.Actor)
		case "attach":
			return b.Attach(c.ID, c.Ref, c.Kind, ledgerPeers{call})
		case "approve":
			return b.Approve(c.ID, c.Actor)
		case "close":
			return b.Close(c.Day, c.Actor)
		case "correction", "reverse":
			return b.Adjust(c.ID, c.Ref, c.Actor, c.Op == "reverse")
		default:
			return application.Unknown
		}
	}))
}
