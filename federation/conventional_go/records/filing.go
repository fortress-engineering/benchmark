package records

import (
	"fmt"

	"network/wire"
)

type registry struct {
	Senders map[string]*sender
	Returns map[string]*report
	Items   map[string]*item
}

type sender struct {
	Unit, Company, Officer, Status string
	Protocol, LastSerial           int
}

type report struct {
	Sender, Preparer, Parent, Status string
	Period, Protocol, Serial, Count  int
	Payload, Reason                  string
}

// Filing administers a sender's return series and frozen bureau submissions.
func Filing(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	r := &registry{
		Senders: make(map[string]*sender),
		Returns: make(map[string]*report),
		Items:   make(map[string]*item),
	}
	return transact("filing", r, previous, c, call)
}

func (r *registry) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "enroll":
		if r.Senders[c.ID] != nil {
			return result("duplicate")
		}
		unit, reply := lookup(call, "charter", "unit", c.Ref, 4)
		if reply.Code != "ok" {
			return reply
		}
		if unit[3] != "active" {
			return result("conflict")
		}
		r.Senders[c.ID] = &sender{Unit: c.Ref, Company: unit[0], Officer: c.Actor, Status: "enabled", Protocol: 1}
		return result("ok")
	case "suspend", "restore", "modernize", "sender", "effective":
		return r.senderCommand(c)
	case "open", "amend":
		return r.draft(c)
	case "include":
		return r.include(c, call)
	case "remove", "item":
		i := r.Items[c.ID]
		if i == nil {
			return result("missing")
		}
		if c.Op == "item" {
			return row(c.ID, "%s:%s:%s:%d:%d:%s", i.Return, i.Kind, i.Key, i.A, i.B, i.Status)
		}
		if i.Status != "included" || r.Returns[i.Return].Status != "draft" {
			return result("conflict")
		}
		i.Status = "removed"
		return result("ok")
	case "void", "submit", "sign", "send", "poll", "filing", "payload", "chain", "totals", "delta":
		f := r.Returns[c.ID]
		if f == nil {
			return result("missing")
		}
		return r.reportCommand(f, c, call)
	default:
		return result("unknown")
	}
}

func (r *registry) senderCommand(c wire.Command) wire.Result {
	s := r.Senders[c.ID]
	if s == nil {
		return result("missing")
	}
	switch c.Op {
	case "suspend":
		if s.Status != "enabled" {
			return result("conflict")
		}
		s.Status = "suspended"
	case "restore":
		if s.Status != "suspended" {
			return result("conflict")
		}
		s.Status = "enabled"
	case "modernize":
		if s.Protocol != 1 {
			return result("conflict")
		}
		s.Protocol = 2
	case "sender":
		return row(c.ID, "%s:%s:%s:%s:%d:%d", s.Unit, s.Company, s.Officer, s.Status, s.Protocol, s.LastSerial)
	case "effective":
		for id, f := range r.Returns {
			if f.Sender == c.ID && f.Period == c.Day && f.Status == "accepted" {
				return row(c.ID, "%s:%d:%d", id, f.Serial, f.Protocol)
			}
		}
		return result("missing")
	}
	return result("ok")
}

func (r *registry) draft(c wire.Command) wire.Result {
	if r.Returns[c.ID] != nil {
		return result("duplicate")
	}
	senderID, period, parent := c.Ref, c.Day, "-"
	if c.Op == "amend" {
		prior := r.Returns[c.Ref]
		if prior == nil {
			return result("missing")
		}
		if prior.Status != "accepted" {
			return result("conflict")
		}
		senderID, period, parent = prior.Sender, prior.Period, c.Ref
	}
	s := r.Senders[senderID]
	if s == nil {
		return result("missing")
	}
	if s.Status != "enabled" {
		return result("conflict")
	}
	if period < 1 || period > 365000 {
		return result("invalid")
	}
	if c.Actor == s.Officer {
		return result("separation")
	}
	for _, f := range r.Returns {
		if f.Sender == senderID && f.Period == period && f.Parent == parent && f.Status != "void" {
			return result("duplicate")
		}
	}
	r.Returns[c.ID] = &report{Sender: senderID, Period: period, Preparer: c.Actor, Parent: parent,
		Protocol: s.Protocol, Status: "draft", Reason: "-"}
	return result("ok")
}

func (r *registry) reportCommand(f *report, c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "void":
		if f.Status != "draft" && f.Status != "rejected" {
			return result("conflict")
		}
		f.Status = "void"
	case "submit":
		return r.submit(c.ID, f)
	case "sign":
		if f.Status != "submitted" {
			return result("conflict")
		}
		s := r.Senders[f.Sender]
		if c.Actor != s.Officer {
			return result("denied")
		}
		reply := call("charter", wire.Command{Op: "sign", ID: c.ID, Ref: c.Ref, Actor: c.Actor, Site: s.Unit,
			Key: "filing", Kind: "report", Amount: f.Count})
		if reply.Code != "ok" {
			return reply
		}
		f.Status = "signed"
	case "send":
		if f.Status != "signed" {
			return result("conflict")
		}
		reply := call("bureau", wire.Command{Op: "receive", ID: c.ID, Ref: f.Sender, Amount: f.Serial,
			Version: f.Protocol, SKU: f.Payload})
		if reply.Code != "ok" {
			return reply
		}
		f.Status = "pending"
	case "poll":
		if f.Status != "pending" {
			return result("conflict")
		}
		fields, reply := lookup(call, "bureau", "status", c.ID, 2)
		if reply.Code != "ok" {
			return reply
		}
		switch fields[0] {
		case "pending":
			return result("waiting")
		case "rejected":
			f.Status, f.Reason = "rejected", fields[1]
		case "accepted":
			f.Status = "accepted"
			if f.Parent != "-" {
				r.Returns[f.Parent].Status = "superseded"
			}
		default:
			return result("corrupt")
		}
	case "filing":
		base := fmt.Sprintf("%s:%d:%s:%s:%s", f.Sender, f.Period, f.Preparer, f.Parent, f.Status)
		if c.Version == 1 {
			return rows(map[string]string{c.ID: base})
		}
		return row(c.ID, "%s:%d:%d:%s", base, f.Protocol, f.Serial, f.Reason)
	case "payload":
		if f.Serial == 0 {
			return result("conflict")
		}
		return rows(map[string]string{c.ID: f.Payload})
	case "chain":
		chain := make(map[string]string)
		for id, other := range r.Returns {
			if f.Sender == other.Sender && f.Period == other.Period && other.Status != "void" {
				chain[id] = fmt.Sprintf("%s:%d:%s", other.Parent, other.Serial, other.Status)
			}
		}
		return rows(chain)
	case "totals":
		return r.totals(c.ID).rows()
	case "delta":
		if f.Parent == "-" || (f.Status != "accepted" && f.Status != "superseded") {
			return result("conflict")
		}
		return r.totals(c.ID).delta(r.totals(f.Parent))
	default:
		return result("unknown")
	}
	return result("ok")
}
