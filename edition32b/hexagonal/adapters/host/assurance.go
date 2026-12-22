package host

import (
	"network/application"
	"network/assurance"
	"network/wire"
)

func Assurance(store application.Repository[assurance.Office], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "scope", "case", "custody", "noticeview", "compliance", "grant", "cost", "evidence":
		return assuranceView(store.Load(), c)
	}
	peer := assurancePeers{call: call}
	return reply(application.Update(store, func(o *assurance.Office) application.Status {
		switch c.Op {
		case "advance":
			return o.Advance(c.Day)
		case "incident":
			return o.Investigate(c.ID, c.Ref, c.SKU, c.Kind, c.Actor, peer)
		case "authorize":
			return o.Authorize(c.ID, c.Actor, c.Amount, c.Day)
		case "dismiss":
			return o.Incidents[c.ID].Dismiss(c.Actor)
		case "alert":
			return o.Alert(c.ID, c.Ref, c.Key, peer)
		case "hold":
			return o.Hold(c.ID, c.Ref, c.Site, c.Units)
		case "isolate":
			return o.Isolate(c.ID, peer)
		case "grade":
			return o.Grade(c.ID, c.Actor, c.Kind)
		case "dispose":
			return o.Dispose(c.ID, peer)
		case "notice":
			return o.Notice(c.ID, c.Ref, c.Key, peer)
		case "screen":
			return o.Notices[c.ID].Screen(peer)
		case "identify":
			return o.Identify(c.ID, peer)
		case "acknowledge":
			return o.Notices[c.ID].Acknowledge(c.Actor)
		case "verify":
			return o.Verify(c.ID, c.Ref, peer)
		case "escalate":
			return o.Escalate(c.ID, c.Actor)
		case "relief":
			return o.Relief(c.ID, c.Ref, c.Actor, c.Amount)
		case "approve":
			return o.Approve(c.ID, c.Actor)
		case "issue":
			return o.Issue(c.ID, peer)
		case "settle":
			return o.Settle(c.ID, peer)
		case "audit":
			return o.Audit(c.ID, c.Ref)
		case "close":
			return o.Close(c.ID, c.Actor)
		default:
			return application.Unknown
		}
	}))
}
