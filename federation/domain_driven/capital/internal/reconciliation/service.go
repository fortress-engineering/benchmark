package reconciliation

import "network/wire"

func (r *Register) Execute(c wire.Command, call wire.Call) wire.Result {
	if reply, ok := r.query(c); ok {
		return reply
	}
	code := r.perform(c, sources{call})
	if code == "" {
		code = "ok"
	}
	return wire.Result{Code: code}
}

func (r *Register) perform(c wire.Command, source sources) string {
	switch c.Op {
	case "advance":
		if c.Day <= r.Today {
			return "stale"
		}
		if c.Day > 365000 {
			return "invalid"
		}
		r.Today = c.Day
		return ""
	case "import":
		return r.receive(c.ID, c.Actor, source)
	case "evidence":
		return r.record(c.ID, c.Ref, c.Actor, c.Kind, c.Key, source)
	case "open":
		if _, i := r.investigation(c.ID); i != nil {
			return "duplicate"
		}
		s := r.Statements[c.Ref]
		if s == nil {
			return "missing"
		}
		return s.open(c.ID, c.Actor, r.Today, c.Day)
	case "escalate", "reject", "resolve":
		wireID, i := r.investigation(c.ID)
		if i == nil {
			return "missing"
		}
		s := r.Statements[wireID]
		if c.Op == "escalate" {
			return s.escalate(i, c.Actor, r.Today)
		}
		if c.Op == "resolve" {
			return s.resolve(i, c.Actor)
		}
		_, p := r.proof(c.Ref)
		return s.reject(i, c.Actor, p, c.Ref)
	case "action":
		return r.refer(c.ID, c.Actor, c.Ref)
	case "approve":
		s := r.Statements[c.ID]
		if s == nil {
			return "missing"
		}
		return s.verify(c.Actor)
	case "propose":
		return r.propose(c.ID, c.Actor)
	case "abandon":
		return r.abandon(c.ID, c.Actor)
	case "seal":
		return r.seal(c.ID, c.Actor, source.audit(c))
	}
	return "unknown"
}
