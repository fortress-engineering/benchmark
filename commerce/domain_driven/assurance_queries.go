package main

import (
	"fmt"
	"network/containment"
	"network/decision"
	"network/relief"
	"network/wire"
)

func complianceFields(c containment.Compliance) string {
	return fmt.Sprintf("%d:%d:%d:%d:%d:%d:%d:%d:%d", c.Scope, c.Free, c.Held, c.Destroyed, c.Released, c.AtRisk, c.Resolved, c.Late, c.Escalated)
}
func costFields(c relief.Cost) string {
	return fmt.Sprintf("%d:%d:%d:%d:%d", c.Proposed, c.Approved, c.Issued, c.Paid, c.Unprovided)
}

func (o assuranceOffice) read(c wire.Command) (wire.Result, bool) {
	id, r := c.ID, o.Cases
	i := r.Incidents[id]
	switch c.Op {
	case "case":
		if i != nil {
			base := fmt.Sprintf("%s:%s:%s:%s:%s:%d", i.Lot, i.SKU, i.Severity, i.Reporter, i.Status, i.Opened)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%s:%d:%d:%d", base, optional(i.Coordinator), i.Deadline, i.Cap, i.Scope), true
		}
	case "scope":
		if i != nil {
			rows := map[string]string{}
			for job, j := range i.Jobs {
				rows[job] = fmt.Sprintf("%d:%s:%d:%d", j.Consumed, j.Status, j.Good, j.Stocked)
			}
			return wire.Result{Code: "ok", Rows: rows}, true
		}
	case "custody":
		if h := r.Holds[id]; h != nil {
			return row(id, "%s:%s:%d:%s:%s:%s", h.Incident, h.Site, h.Units, h.Status, optional(h.Decision), optional(h.Inspector)), true
		}
	case "noticeview":
		if n := r.Notices[id]; n != nil {
			return row(id, "%s:%s:%s:%s:%s:%s:%d:%s:%d", n.Alert, n.Device, n.Owner, n.Sale, optional(n.Offer), n.Status, n.Notified, optional(n.Ticket), n.Close), true
		}
	case "grant":
		if g := o.Grants[id]; g != nil {
			return row(id, "%s:%d:%s:%s:%d", g.Notice, g.Amount, g.Status, optional(g.Approver), g.Period), true
		}
	case "compliance":
		if i != nil {
			return row(id, "%s", complianceFields(r.Compliance(id, o.Today))), true
		}
	case "cost":
		if i != nil {
			return row(id, "%s", costFields(o.capture(id).Cost)), true
		}
	case "evidence":
		if a, ok := o.Audits[id]; ok {
			base := fmt.Sprintf("%s:%d:%s:%s", a.Incident, a.Day, a.Status, complianceFields(a.Compliance))
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%s", base, costFields(a.Cost)), true
		}
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
