// Package finance adapts the group's charter and treasury use cases to wire.
package finance

import (
	"fmt"
	"network/group/finance/charter"
	"network/wire"
)

func reply(code string) wire.Result { return wire.Result{Code: code} }
func row(id, format string, args ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: fmt.Sprintf(format, args...)}}
}
func optional(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

func Charter(previous []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
	r := loadRegistry(previous)
	if r == nil {
		return previous, reply("corrupt")
	}
	result := directoryRequest(r, c)
	if result.Code != "ok" || result.Rows != nil {
		return previous, result
	}
	return saveRegistry(r), result
}

func directoryRequest(r *charter.Registry, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "company":
		return reply(r.Incorporate(id, c.Actor, c.Kind))
	case "branch":
		return reply(r.Establish(id, c.Ref, c.Actor, c.Amount))
	case "freeze", "thaw":
		return reply(r.SetFrozen(id, c.Op == "freeze"))
	case "halt", "resume":
		return reply(r.SetHalted(id, c.Op == "halt"))
	case "appoint":
		return reply(r.Appoint(id, c.Actor))
	case "cap":
		return reply(r.Cap(id, c.Amount))
	case "advance":
		return reply(r.Advance(c.Day))
	case "grant":
		return reply(r.Grant(id, c.Ref, c.Actor, c.Key, c.Kind, c.Amount, c.Day))
	case "sponsor":
		return reply(r.Sponsor(id, c.Ref, c.Actor, c.Key, c.Amount, c.Day, c.Units))
	case "revoke":
		return reply(r.Revoke(id, c.Actor))
	case "upgrade":
		return reply(r.Upgrade())
	case "sign":
		return reply(r.Sign(charter.Request{Consumer: c.Key, ID: id}, charter.Authorization{
			Mandate: c.Ref, Unit: c.Site, Holder: c.Actor, Role: c.Kind, Amount: c.Amount,
		}))
	case "firm":
		f := r.Companies[id]
		if f == nil {
			return reply("missing")
		}
		return row(id, "%s:%s:%s", f.Owner, f.Currency, f.Status)
	case "unit":
		u := r.Units[id]
		if u == nil {
			return reply("missing")
		}
		return row(id, "%s:%s:%d:%s", u.Company, u.Supervisor, u.Ceiling, u.Status)
	case "generation":
		return row("schema", "%d:%d", r.Generation, r.Today)
	case "permit":
		m := r.Mandates[id]
		if m == nil {
			return reply("missing")
		}
		return row(id, "%s:%s:%s:%d:%d:%s:%d", m.Unit, m.Holder, m.Role, m.Budget, m.Expiry, m.Status, m.Spent)
	case "terms":
		m, code := r.Terms(id)
		if code != "ok" {
			return reply(code)
		}
		return row(id, "%s:%d:%d:%d", optional(m.Parent), m.MaxCount, m.Count, m.Remaining())
	case "receipt":
		s, ok := r.Receipts.Lookup(charter.Request{Consumer: c.Key, ID: id})
		if !ok {
			return reply("missing")
		}
		return row(id, "%s:%s:%s:%s:%d:%d", s.Mandate, s.Unit, s.Holder, s.Role, s.Amount, s.Day)
	case "audit":
		charged, code := r.Audit(id)
		if code != "ok" {
			return reply(code)
		}
		rows := make(map[string]string, len(charged))
		for k, s := range charged {
			rows[k.Consumer+"/"+k.ID] = fmt.Sprintf("%s:%d:%d", s.Mandate, s.Amount, s.Day)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "usage":
		u, code := r.Usage(id)
		if code != "ok" {
			return reply(code)
		}
		return row(id, "%d:%d:%d", u.Actors, u.Amount, u.Count)
	default:
		return reply("unknown")
	}
}
