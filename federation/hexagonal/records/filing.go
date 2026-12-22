package records

import (
	"fmt"

	"network/group/records/internal/filing"
	"network/wire"
)

func Filing(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return handle("filing", previous, filing.New, func(b *filing.Book) wire.Result {
		return dispatchReturn(b, c, remote{call})
	})
}

func dispatchReturn(b *filing.Book, c wire.Command, p remote) wire.Result {
	switch c.Op {
	case "enroll":
		return changed(b.Enroll(c.ID, c.Ref, c.Actor, p))
	case "suspend":
		return changed(b.Suspend(c.ID))
	case "restore":
		return changed(b.Restore(c.ID))
	case "modernize":
		return changed(b.Modernize(c.ID))
	case "open":
		return changed(b.Open(c.ID, c.Ref, c.Actor, c.Day))
	case "amend":
		return changed(b.Amend(c.ID, c.Ref, c.Actor))
	case "void":
		return changed(b.Void(c.ID))
	case "include":
		return changed(b.Include(c.ID, c.Ref, c.Kind, c.Key, p))
	case "remove":
		return changed(b.Remove(c.ID))
	case "submit":
		return changed(b.Submit(c.ID))
	case "sign":
		return changed(b.Sign(c.ID, c.Ref, c.Actor, p))
	case "send":
		return changed(b.Send(c.ID, p))
	case "poll":
		return changed(b.Poll(c.ID, p))
	case "sender":
		s := b.Senders[c.ID]
		if s == nil {
			return reject("missing")
		}
		return single(c.ID, "%s:%s:%s:%s:%d:%d", s.Unit, s.Company, s.Officer, s.Status, s.Protocol, s.LastSerial)
	case "filing":
		r := b.Returns[c.ID]
		if r == nil {
			return reject("missing")
		}
		base := fmt.Sprintf("%s:%d:%s:%s:%s", r.Sender, r.Period, r.Preparer, optional(r.Parent), r.Status)
		if c.Version == 1 {
			return single(c.ID, "%s", base)
		}
		return single(c.ID, "%s:%d:%d:%s", base, r.Protocol, r.Serial, optional(r.Reason))
	case "item":
		i := b.Items[c.ID]
		if i == nil {
			return reject("missing")
		}
		return single(c.ID, "%s:%s:%s:%d:%d:%s", i.Return, i.Kind, i.Key, i.A, i.B, i.Status)
	case "totals":
		totals := b.Totals(c.ID)
		if totals == nil {
			return reject("missing")
		}
		out := map[string]string{}
		for kind, t := range totals {
			out[kind] = fmt.Sprintf("%d:%d:%d", t.Count, t.A, t.B)
		}
		return rows(out)
	case "payload":
		payload, failure := b.Payload(c.ID)
		if failure != "" {
			return reject(failure)
		}
		return single(c.ID, "%s", payload)
	case "effective":
		id, r := b.Effective(c.ID, c.Day)
		if r == nil {
			return reject("missing")
		}
		return single(c.ID, "%s:%d:%d", id, r.Serial, r.Protocol)
	case "delta":
		delta, failure := b.Delta(c.ID)
		if failure != "" {
			return reject(failure)
		}
		out := map[string]string{}
		for kind, t := range delta {
			out[kind] = fmt.Sprintf("%d:%d", t.A, t.B)
		}
		return rows(out)
	case "chain":
		chain := b.Chain(c.ID)
		if chain == nil {
			return reject("missing")
		}
		out := map[string]string{}
		for id, r := range chain {
			out[id] = fmt.Sprintf("%s:%d:%s", optional(r.Parent), r.Serial, r.Status)
		}
		return rows(out)
	default:
		return reject("unknown")
	}
}
