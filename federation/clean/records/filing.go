package records

import (
	"network/group/records/internal/filing"
	"network/wire"
)

func fileCommand(s filing.Service, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "enroll":
		return result(s.Enroll(id, c.Ref, c.Actor))
	case "suspend", "restore", "modernize":
		return result(s.Administer(id, c.Op))
	case "sender":
		sender := s.Senders[id]
		if sender == nil {
			return result("missing")
		}
		return row(id, sender.Unit, sender.Company, sender.Officer, sender.Status, sender.Protocol, sender.LastSerial)
	case "open":
		return result(s.Open(id, c.Ref, c.Actor, c.Day))
	case "amend":
		return result(s.Amend(id, c.Ref, c.Actor))
	case "void":
		return result(s.Void(id))
	case "payload":
		payload, err := s.Payload(id)
		if err != "" {
			return result(err)
		}
		return row(id, payload)
	case "filing":
		r := s.Returns[id]
		if r == nil {
			return result("missing")
		}
		if c.Version == 1 {
			return row(id, r.Sender, r.Period, r.Preparer, r.Parent, r.Status)
		}
		return row(id, r.Sender, r.Period, r.Preparer, r.Parent, r.Status, r.Protocol, r.Serial, r.Reason)
	case "include":
		return result(s.Include(id, c.Ref, c.Kind, c.Key))
	case "remove":
		return result(s.Remove(id))
	case "item":
		i := s.Items[id]
		if i == nil {
			return result("missing")
		}
		return row(id, i.Return, i.Kind, i.Key, i.A, i.B, i.Status)
	case "submit":
		return result(s.Submit(id))
	case "sign":
		return result(s.Sign(id, c.Ref, c.Actor))
	case "send":
		return result(s.Send(id))
	case "poll":
		return result(s.Poll(id))
	case "effective":
		ref, r, err := s.Effective(id, c.Day)
		if err != "" {
			return result(err)
		}
		return row(id, ref, r.Serial, r.Protocol)
	case "chain":
		chain, err := s.Chain(id)
		if err != "" {
			return result(err)
		}
		data := map[string]string{}
		for key, r := range chain {
			data[key] = format(r.Parent, r.Serial, r.Status)
		}
		return rows(data)
	case "totals":
		totals, err := s.Totals(id)
		if err != "" {
			return result(err)
		}
		data := map[string]string{}
		for kind, total := range totals {
			data[kind] = format(total.Count, total.A, total.B)
		}
		return rows(data)
	case "delta":
		delta, err := s.Delta(id)
		if err != "" {
			return result(err)
		}
		data := map[string]string{}
		for kind, t := range delta {
			data[kind] = format(t.A, t.B)
		}
		return rows(data)
	default:
		return result("unknown")
	}
}
