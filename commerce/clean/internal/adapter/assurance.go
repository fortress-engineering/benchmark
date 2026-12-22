package adapter

import (
	"encoding/json"
	"fmt"
	"network/internal/application"
	"network/internal/domain"
	"network/wire"
)

func Assurance(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	a := application.NewAssurance()
	if previous != nil {
		if err := json.Unmarshal(previous, a); err != nil {
			panic(err)
		}
	}
	cmd := application.AssuranceCommand{Key: c.Key, Command: application.Command{
		Op: c.Op, ID: c.ID, Ref: c.Ref, SKU: c.SKU, Site: c.Site, Actor: c.Actor, Kind: c.Kind,
		Units: c.Units, Amount: c.Amount, Day: c.Day,
	}}
	r := a.Handle(cmd, assurancePeers{gateway{call}})
	if r.Fault != "" {
		return previous, wire.Result{Code: string(r.Fault)}
	}
	if r.View != nil {
		return previous, wire.Result{Code: "ok", Rows: presentAssurance(r, c.Version)}
	}
	next, err := json.Marshal(a)
	if err != nil {
		panic(err)
	}
	return next, wire.Result{Code: "ok"}
}

func complianceRow(c domain.Compliance) string {
	return row(c.Scope, c.Free, c.Held, c.Destroyed, c.Released, c.AtRisk, c.Resolved, c.Late, c.Escalated)
}

func reliefRow(c domain.ReliefCost) string {
	return row(c.Proposed, c.Approved, c.Issued, c.Paid, c.Unprovided)
}

func presentAssurance(r application.Result, version int) map[string]string {
	rows := make(map[string]string)
	switch v := r.View.(type) {
	case map[string]domain.Exposure:
		for id, j := range v {
			rows[id] = row(j.Consumed, j.Status, j.Good, j.Stocked)
		}
	case domain.Incident:
		base := row(v.Lot, v.SKU, v.Severity, v.Reporter, v.Status, v.Opened)
		if version != 1 {
			base = row(base, v.Coordinator, v.Deadline, v.Cap, v.Scope)
		}
		rows[r.Key] = base
	case domain.StockHold:
		rows[r.Key] = row(v.Incident, v.Site, v.Units, v.Status, v.Decision, v.Inspector)
	case domain.Notice:
		rows[r.Key] = row(v.Alert, v.Device, v.Owner, v.Sale, v.Offer, v.Status, v.Notified, v.Ticket, v.Close)
	case domain.Grant:
		rows[r.Key] = row(v.Notice, v.Amount, v.Status, v.Approver, v.Period)
	case domain.Compliance:
		rows[r.Key] = complianceRow(v)
	case domain.ReliefCost:
		rows[r.Key] = reliefRow(v)
	case domain.IncidentAudit:
		base := row(v.Incident, v.Day, v.Status, complianceRow(v.Compliance))
		if version != 1 {
			base = row(base, reliefRow(v.Cost))
		}
		rows[r.Key] = base
	default:
		panic(fmt.Sprintf("unhandled assurance view %T", v))
	}
	return rows
}
