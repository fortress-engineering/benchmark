package records

import (
	"network/group/records/internal/disclosure"
	"network/wire"
)

func disclosureCommand(s disclosure.Service, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "advance":
		return result(s.Advance(c.Day))
	case "collection":
		return result(s.Collection(id, c.Site, c.Actor, c.Day))
	case "lock", "unlock":
		return result(s.Secure(id, c.Op))
	case "inventory":
		v := s.Vaults[id]
		if v == nil {
			return result("missing")
		}
		stored, erased := s.Inventory(id)
		return row(id, v.Unit, v.Custodian, v.Retention, v.Status, stored, erased)
	case "capture":
		return result(s.Capture(id, c.Ref, c.Key))
	case "fetch":
		return result(s.Fetch(id))
	case "hold":
		return result(s.Hold(id, c.Ref, c.Actor))
	case "release":
		return result(s.Release(id, c.Actor))
	case "restriction":
		h := s.Holds[id]
		if h == nil {
			return result("missing")
		}
		return row(id, h.Document, h.Holder, h.Status)
	case "nominate":
		return result(s.Nominate(id, c.Actor))
	case "extend", "erase", "rescue":
		return result(s.Retain(id, c.Op, c.Actor, c.Day))
	case "document":
		d := s.Documents[id]
		if d == nil {
			return result("missing")
		}
		return row(id, d.Vault, d.Filing, d.Sender, d.Period, d.Protocol, d.Status, d.Until, s.ActiveHolds(id))
	case "request":
		return result(s.Request(id, c.Ref, c.Actor, c.Kind, c.Day, c.Units))
	case "sign":
		return result(s.Sign(id, c.Actor, c.Ref))
	case "reject", "review", "revoke", "expire":
		return result(s.Decide(id, c.Op, c.Actor))
	case "access":
		r := s.Requests[id]
		if r == nil {
			return result("missing")
		}
		return row(id, r.Document, r.Recipient, r.Kind, r.Expiry, r.Views, r.Used, r.Status)
	case "view":
		return result(s.View(id, c.Ref, c.Actor))
	case "read":
		reading, err := s.Read(id, c.Actor)
		if err != "" {
			return result(err)
		}
		if reading.Summary == nil {
			return row(id, reading.Payload)
		}
		data := map[string]string{}
		for kind, t := range reading.Summary {
			data[kind] = format(t.Count, t.A, t.B)
		}
		return rows(data)
	case "audit":
		entries, err := s.Audit(id)
		if err != "" {
			return result(err)
		}
		data := map[string]string{}
		for key, e := range entries {
			data[key] = format(e.Request, e.Recipient, e.Kind, e.Day)
		}
		return rows(data)
	default:
		return result("unknown")
	}
}
