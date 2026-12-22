package records

import (
	"fmt"

	"network/group/records/internal/disclosure"
	"network/wire"
)

func Disclosure(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return handle("disclosure", previous, disclosure.New, func(a *disclosure.Archive) wire.Result {
		return dispatchVault(a, c, remote{call})
	})
}

func dispatchVault(a *disclosure.Archive, c wire.Command, p remote) wire.Result {
	switch c.Op {
	case "advance":
		return changed(a.Advance(c.Day))
	case "collection":
		return changed(a.Collection(c.ID, c.Site, c.Actor, c.Day, p))
	case "lock":
		return changed(a.Lock(c.ID))
	case "unlock":
		return changed(a.Unlock(c.ID))
	case "capture":
		return changed(a.Capture(c.ID, c.Ref, c.Key, p))
	case "fetch":
		return changed(a.Fetch(c.ID, p))
	case "hold":
		return changed(a.Hold(c.ID, c.Ref, c.Actor))
	case "release":
		return changed(a.Release(c.ID, c.Actor))
	case "extend":
		return changed(a.Extend(c.ID, c.Day))
	case "request":
		return changed(a.Request(c.ID, c.Ref, c.Actor, c.Kind, c.Day, c.Units))
	case "reject":
		return changed(a.Reject(c.ID, c.Actor))
	case "review":
		return changed(a.Review(c.ID, c.Actor))
	case "sign":
		return changed(a.Sign(c.ID, c.Actor, c.Ref, p))
	case "revoke":
		return changed(a.Revoke(c.ID, c.Actor))
	case "expire":
		return changed(a.Expire(c.ID))
	case "view":
		return changed(a.View(c.ID, c.Ref, c.Actor))
	case "nominate":
		return changed(a.Nominate(c.ID, c.Actor))
	case "rescue":
		return changed(a.Rescue(c.ID, c.Actor))
	case "erase":
		return changed(a.Erase(c.ID, c.Actor))
	case "document":
		d := a.Documents[c.ID]
		if d == nil {
			return reject("missing")
		}
		return single(c.ID, "%s:%s:%s:%d:%d:%s:%d:%d", d.Vault, d.Filing, d.Sender, d.Period, d.Protocol, d.Status, d.Until, a.HoldCount(c.ID))
	case "restriction":
		h := a.Holds[c.ID]
		if h == nil {
			return reject("missing")
		}
		return single(c.ID, "%s:%s:%s", h.Document, h.Holder, h.Status)
	case "access":
		r := a.Requests[c.ID]
		if r == nil {
			return reject("missing")
		}
		return single(c.ID, "%s:%s:%s:%d:%d:%d:%s", r.Document, r.Recipient, r.Kind, r.Expiry, r.Views, r.Used, r.Status)
	case "read":
		result, failure := a.Read(c.ID, c.Actor)
		if failure != "" {
			return reject(failure)
		}
		if result.Summary == nil {
			return single(c.ID, "%s", result.Full)
		}
		out := map[string]string{}
		for kind, t := range result.Summary {
			out[kind] = fmt.Sprintf("%d:%d:%d", t.Count, t.A, t.B)
		}
		return rows(out)
	case "audit":
		tickets := a.Audit(c.ID)
		if tickets == nil {
			return reject("missing")
		}
		out := map[string]string{}
		for id, t := range tickets {
			r := a.Requests[t.Request]
			out[id] = fmt.Sprintf("%s:%s:%s:%d", t.Request, r.Recipient, r.Kind, t.Day)
		}
		return rows(out)
	case "inventory":
		v, stored, erased := a.Inventory(c.ID)
		if v == nil {
			return reject("missing")
		}
		return single(c.ID, "%s:%s:%d:%s:%d:%d", v.Unit, v.Custodian, v.Retention, v.Status, stored, erased)
	default:
		return reject("unknown")
	}
}
