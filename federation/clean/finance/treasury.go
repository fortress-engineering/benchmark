package finance

import (
	"network/group/finance/domain"
	"network/group/finance/usecase"
	"network/wire"
)

func treasuryCommand(t usecase.Treasury, c wire.Command) wire.Result {
	switch c.Op {
	case "pocket":
		return outcome(t.Pocket(c.ID, c.Ref, c.Kind))
	case "deposit":
		return outcome(t.Deposit(c.ID, c.Ref, c.Amount))
	case "suspend":
		return outcome(t.Suspend(c.ID))
	case "reopen":
		return outcome(t.Reopen(c.ID))
	case "corridor":
		return outcome(t.Corridor(c.ID, c.Ref, c.Key, c.Amount, c.Tax))
	case "amend":
		return outcome(t.Amend(c.ID, c.Amount, c.Tax))
	case "stop":
		return outcome(t.Stop(c.ID))
	case "start":
		return outcome(t.Start(c.ID))
	case "advance":
		return outcome(domain.Advance(&t.Today, c.Day))
	case "draft":
		return outcome(t.Draft(c.ID, c.Ref, c.Actor, c.Amount, c.Day))
	case "position":
		p := t.Pockets[c.ID]
		if p == nil {
			return outcome(domain.Missing)
		}
		return row(c.ID, p.Unit, p.Company, p.Channel, p.Status, p.Cash, p.Reserved, p.Incoming, p.Blocked, p.Available())
	case "route":
		f := t.Facilities[c.ID]
		if f == nil {
			return outcome(domain.Missing)
		}
		return row(c.ID, f.Source, f.Target, f.Limit, f.Rate, f.Status, f.Exposure, f.Tolls)
	case "balance":
		rows := make(map[string]string)
		for company, b := range t.Balance() {
			rows[company] = value(b.Cash, b.Reserved, b.Incoming, b.Blocked)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "reserve", "approve", "cancel", "submit", "transmit", "locate", "settle",
		"accept", "dispute", "uphold", "recall", "compensate", "reconcile", "wire":
		e, err := t.Execution(c.ID)
		if err != "" {
			return outcome(err)
		}
		return execute(e, c)
	default:
		return outcome("unknown")
	}
}

func execute(e usecase.Execution, c wire.Command) wire.Result {
	switch c.Op {
	case "reserve":
		return outcome(e.Hold(c.Key, c.Actor))
	case "approve":
		return outcome(e.Approve())
	case "cancel":
		return outcome(e.Cancel())
	case "submit":
		return outcome(e.Submit())
	case "transmit":
		return outcome(e.Transmit())
	case "locate":
		return outcome(e.Locate())
	case "settle":
		return outcome(e.Post())
	case "accept":
		return outcome(e.Receive(c.Key, c.Actor))
	case "dispute":
		return outcome(e.Dispute(c.Actor))
	case "uphold":
		return outcome(e.Uphold())
	case "recall":
		return outcome(e.Recall())
	case "compensate":
		return outcome(e.Reverse())
	case "reconcile":
		status, err := e.Reconcile()
		if err != "" {
			return outcome(err)
		}
		return row(c.ID, status)
	case "wire":
		w := e.Wire
		return row(c.ID, w.Facility, w.Principal, w.Toll, w.Expiry, w.Maker, w.Mandate, w.Approver, w.Status)
	default:
		return outcome("unknown")
	}
}
