package roster

import (
	"network/group/workforce/internal/exchange"
	"network/wire"
)

// charter translates unit projections and signs attendance under a stable
// request ID. The charter retains the binding across lost acknowledgments.
type charter struct{ call wire.Call }

func (ch charter) activeCompany(unit string) (string, string) {
	fields, code := exchange.Read(ch.call, "charter", "unit", unit, 4)
	if code != "" {
		return "", code
	}
	if fields[3] != "active" {
		return "", "conflict"
	}
	return fields[0], ""
}
func (ch charter) sign(e endorsement) string {
	_, code := exchange.Request(ch.call, "charter", wire.Command{
		Op: "sign", ID: e.Shift, Ref: e.Mandate, Site: e.Unit, Actor: e.Supervisor,
		Key: "roster", Kind: "employ", Amount: e.Hours,
	})
	return code
}

func (s *schedule) Execute(c wire.Command, call wire.Call) (exchange.Rows, string) {
	id := c.ID
	switch c.Op {
	case "office":
		return nil, s.openOffice(id, c.Ref, c.Actor, c.Amount, charter{call}.activeCompany)
	case "limit":
		return nil, s.resize(id, c.Amount)
	case "person":
		return nil, s.hire(id, c.Ref, c.Actor, terms{c.Amount, c.Units})
	case "suspend":
		return nil, s.Workers[id].transition("employed", "suspended")
	case "restore":
		return nil, s.Workers[id].transition("suspended", "employed")
	case "revise":
		return nil, s.Workers[id].revise(terms{c.Amount, c.Units})
	case "advance":
		return nil, s.advance(c.Day)
	case "skill":
		return nil, s.certify(id, c.Ref, c.Kind, c.Day)
	case "invalidate":
		return nil, s.Certificates[id].revoke()
	case "holiday":
		return nil, s.holiday(id, c.Day)
	case "request":
		return nil, s.request(id, c.Ref, interval{c.Day, c.Day + c.Units})
	case "decide":
		return nil, s.decide(id, c.Actor, c.Kind)
	case "withdraw":
		return nil, s.Leaves[id].withdraw(s.Now)
	case "shift":
		return nil, s.vacancy(id, c.Ref, c.Kind, interval{c.Day, c.Day + c.Units})
	case "offer":
		return nil, s.offer(id, c.Ref)
	case "retract":
		return nil, s.Shifts[id].retract()
	case "publish":
		return nil, s.publish(id, c.Actor)
	case "cancel":
		return nil, s.Shifts[id].cancel(s.Now)
	case "enter":
		return nil, s.enter(id, c.Actor)
	case "miss":
		return nil, s.Shifts[id].miss(s.Now)
	case "exit":
		return nil, s.exit(id, c.Actor)
	case "amend":
		return nil, s.amend(id, c.Actor, interval{c.Day, c.Day + c.Units})
	case "approve":
		return nil, s.approve(id, c.Ref, c.Actor, charter{call}.sign)
	default:
		return s.project(c)
	}
}
