package finance

import (
	"strings"

	"network/wire"
)

func (b booking) payload(op, id string) wire.Command {
	return wire.Command{
		Op: op, ID: id, Ref: b.route.Source, Key: b.route.Target, Kind: b.source.Channel, Amount: b.Principal, Tax: b.Toll,
	}
}

func (b booking) clear(c wire.Command, call wire.Call) wire.Result {
	if b.Status != "pending" {
		return status("conflict")
	}
	op := "commit"
	if c.Op == "locate" {
		op = "find"
	}
	reply := contact(call, "switchboard", b.payload(op, c.ID))
	switch reply.Code {
	case "ok":
		b.Status = "sent"
	case "rejected":
		b.release()
		b.Status = "rejected"
	default:
		return reply
	}
	return status("ok")
}

// The switchboard may already have committed a transaction whose response
// never reached treasury. Reconciliation reports that fact without advancing it.
func (b booking) reconcile(id string, call wire.Call) wire.Result {
	reply := contact(call, "switchboard", wire.Command{Op: "record", ID: id})
	if reply.Code == "missing" {
		switch b.Status {
		case "draft", "held", "ready", "pending", "cancelled":
			return row(id, "absent")
		default:
			return status("mismatch")
		}
	}
	if reply.Code != "ok" {
		return reply
	}
	expected := columns(b.route.Source, b.route.Target, b.source.Channel, b.Principal, b.Toll) + ":"
	peer, match := strings.CutPrefix(reply.Rows[id], expected)
	if !match {
		return status("mismatch")
	}
	switch peer {
	case "committed":
		switch b.Status {
		case "pending", "sent", "posted", "final", "contested", "recalling":
			return row(id, peer)
		}
	case "reversed":
		if b.Status == "recalling" || b.Status == "reversed" {
			return row(id, peer)
		}
	case "rejected":
		if b.Status == "pending" || b.Status == "rejected" {
			return row(id, peer)
		}
	}
	return status("mismatch")
}
