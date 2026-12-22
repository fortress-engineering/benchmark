package border

import (
	"network/group/border/internal/customs"
	"network/wire"
)

func customsWrite(r *customs.Register, c wire.Command, p peers) string {
	switch c.Op {
	case "advance":
		return r.Advance(c.Day)
	case "importer":
		return r.Enroll(c.ID, c.Ref, c.Actor, p)
	case "suspend":
		return r.Suspend(c.ID)
	case "license":
		return r.License(c.ID)
	case "tariff":
		return r.Schedule(c.ID, customs.Tariff{SKU: c.SKU, Origin: c.Kind, DutyRate: c.Amount, VATRate: c.Tax, Start: c.Day})
	case "ban", "lift":
		return r.Prohibit(c.ID, c.Op == "ban")
	case "bond":
		return r.Guarantee(c.ID, c.Ref, c.Amount, c.Day)
	case "manifest":
		return r.Manifest(c.ID, c.Ref, c.Site, c.Kind, c.Actor)
	case "goods":
		return r.List(c.ID, c.Ref, c.SKU, c.Units, c.Amount)
	case "remove":
		return r.Remove(c.ID)
	case "file":
		return r.File(c.ID, c.Key)
	case "withdraw":
		return r.Withdraw(c.ID)
	case "inspect":
		return r.Inspect(c.ID, c.Actor, c.Kind, c.Amount)
	case "appeal":
		return r.Appeal(c.ID, c.Actor)
	case "decide":
		return r.Decide(c.ID, c.Actor, c.Amount)
	case "concede":
		return r.Concede(c.ID)
	case "remit":
		return r.Remit(c.ID, c.Ref, c.Key, c.Amount, c.Actor, p)
	case "authorize":
		return r.Authorize(c.ID, c.Key, c.Actor, p)
	case "permit":
		return r.Permit(c.ID, c.Ref, c.Units)
	case "retract":
		return r.Retract(c.ID)
	case "consign":
		return r.Consign(c.ID)
	case "unload":
		return r.Unload(c.ID, p)
	case "finish":
		return r.Finish(c.ID)
	default:
		return "unknown"
	}
}

func customsRead(r *customs.Register, c wire.Command) (wire.Result, bool) {
	id := c.ID
	switch c.Op {
	case "identity":
		if a := r.Importers[id]; a != nil {
			return row(id, a.Unit, a.Company, a.Broker, a.Status), true
		}
	case "quote":
		q, failure := r.Quote(c.SKU, c.Kind, c.Amount)
		if failure != "" {
			return wire.Result{Code: failure}, true
		}
		return row(id, q.Schedule, q.Duty, q.VAT, q.Duty+q.VAT), true
	case "coverage":
		if b := r.Bonds[id]; b != nil {
			return row(id, b.Importer, b.Limit, b.Expiry, b.Exposure), true
		}
	case "declaration":
		if d := r.Declarations[id]; d != nil {
			return row(id, d.Importer, d.Site, d.Origin, d.Status, d.Bond, d.Duty, d.VAT, d.Paid, d.Penalty), true
		}
	case "item":
		if i := r.Items[id]; i != nil {
			values := []any{i.Declaration, i.SKU, i.Units, i.Value, i.Status, i.Schedule, i.Duty, i.VAT}
			if c.Version != 1 {
				values = append(values, i.Released, i.Reserved)
			}
			return row(id, values...), true
		}
	case "payment":
		if e, ok := r.Payments[id]; ok {
			return row(id, e.Declaration, e.Wire, e.Amount, e.Actor), true
		}
	case "delivery":
		if d := r.Deliveries[id]; d != nil {
			return row(id, d.Item, d.Units, d.Status), true
		}
	case "summary":
		totals, failure := r.Summary(id)
		if failure != "" {
			return wire.Result{Code: failure}, true
		}
		rows := make(map[string]string, len(totals))
		for site, t := range totals {
			rows[site] = fields(t.Duty, t.VAT, t.Penalty, t.Paid, t.Outstanding, t.Released)
		}
		return wire.Result{Code: "ok", Rows: rows}, true
	default:
		return wire.Result{}, false
	}
	return wire.Result{Code: "missing"}, true
}
