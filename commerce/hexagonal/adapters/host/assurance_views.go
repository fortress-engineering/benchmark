package host

import (
	"fmt"

	"network/application"
	"network/assurance"
	"network/wire"
)

func complianceFields(c assurance.Compliance) []any {
	return []any{c.Scope, c.Free, c.Held, c.Destroyed, c.Released, c.AtRisk, c.Resolved, c.Late, c.Escalated}
}

func reliefFields(c assurance.Cost) []any {
	return []any{c.Proposed, c.Approved, c.Issued, c.Paid, c.Unprovided}
}

func assuranceView(o *assurance.Office, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "scope":
		if i := o.Incidents[id]; i != nil {
			rows := make(map[string]string)
			for key, j := range i.Jobs {
				rows[key] = fmt.Sprintf("%d:%s:%d:%d", j.Consumed, j.Status, j.Good, j.Stocked)
			}
			return wire.Result{Code: "ok", Rows: rows}
		}
	case "case":
		if i := o.Incidents[id]; i != nil {
			fields := []any{i.Lot, i.SKU, i.Severity, i.Reporter, i.Status, i.Opened}
			if c.Version != 1 {
				fields = append(fields, i.Coordinator, i.Deadline, i.Cap, i.Scope)
			}
			return row(id, fields...)
		}
	case "custody":
		if h := o.Holds[id]; h != nil {
			return row(id, h.Incident, h.Site, h.Units, h.Status, h.Decision, h.Inspector)
		}
	case "noticeview":
		if n := o.Notices[id]; n != nil {
			return row(id, n.Alert, n.Device, n.Owner, n.Sale, n.Offer, n.Status, n.Notified, n.Ticket, n.CloseDay)
		}
	case "compliance":
		if o.Incidents[id] != nil {
			return row(id, complianceFields(o.Compliance(id))...)
		}
	case "grant":
		if g := o.Grants[id]; g != nil {
			return row(id, g.Notice, g.Amount, g.Status, g.Approver, g.Period)
		}
	case "cost":
		if o.Incidents[id] != nil {
			return row(id, reliefFields(o.Cost(id))...)
		}
	case "evidence":
		if a := o.Audits[id]; a != nil {
			fields := append([]any{a.Incident, a.Day, a.Status}, complianceFields(a.Compliance)...)
			if c.Version != 1 {
				fields = append(fields, reliefFields(a.Cost)...)
			}
			return row(id, fields...)
		}
	}
	return reply(application.Missing)
}
