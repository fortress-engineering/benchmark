package border

import (
	"network/group/border/internal/customs"
	"network/group/border/internal/customs/model"
	"network/wire"
)

func customsRequest(o customs.Office, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "advance":
		return status(o.Advance(c.Day))
	case "importer":
		return status(o.Enroll(id, c.Ref, c.Actor))
	case "suspend":
		return status(o.Suspend(id))
	case "license":
		return status(o.License(id))
	case "tariff":
		return status(o.Tariff(id, model.Schedule{SKU: c.SKU, Origin: c.Kind, Rate: c.Amount, VATRate: c.Tax, Start: c.Day}))
	case "ban", "lift":
		return status(o.SetBan(id, c.Op == "ban"))
	case "bond":
		return status(o.Bond(id, c.Ref, c.Amount, c.Day))
	case "manifest":
		return status(o.Manifest(id, c.Ref, c.Site, c.Kind, c.Actor))
	case "goods":
		return status(o.Goods(id, c.Ref, c.SKU, c.Units, c.Amount))
	case "remove":
		return status(o.Remove(id))
	case "file":
		return status(o.File(id, c.Key))
	case "withdraw":
		return status(o.Withdraw(id))
	case "inspect":
		return status(o.Inspect(id, c.Actor, c.Kind, c.Amount))
	case "appeal":
		return status(o.Appeal(id, c.Actor))
	case "decide":
		return status(o.Decide(id, c.Actor, c.Amount))
	case "concede":
		return status(o.Concede(id))
	case "remit":
		return status(o.Remit(id, model.Payment{Declaration: c.Ref, Wire: c.Key, Amount: c.Amount, Actor: c.Actor}))
	case "authorize":
		return status(o.Authorize(id, c.Key, c.Actor))
	case "permit":
		return status(o.Permit(id, c.Ref, c.Units))
	case "retract":
		return status(o.Retract(id))
	case "consign":
		return status(o.Consign(id))
	case "unload":
		return status(o.Unload(id))
	case "finish":
		return status(o.Finish(id))
	default:
		return customsProjection(o, c)
	}
}

func customsProjection(o customs.Office, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "identity":
		if i := o.Importers[id]; i != nil {
			return one(id, i.Unit, i.Company, i.Broker, i.Status)
		}
	case "quote":
		a, err := o.Quote(c.SKU, c.Kind, c.Amount)
		if err != "" {
			return status(err)
		}
		return one(id, a.Schedule, a.Duty, a.VAT, a.Total())
	case "coverage":
		if b := o.Bonds[id]; b != nil {
			return one(id, b.Importer, b.Limit, b.Expiry, b.Exposure)
		}
	case "declaration":
		if d := o.Declarations[id]; d != nil {
			return one(id, d.Importer, d.Site, d.Origin, d.Status, d.Bond, d.Duty, d.VAT, d.Paid, d.Penalty)
		}
	case "item":
		if i := o.Items[id]; i != nil {
			fields := []any{i.Declaration, i.SKU, i.Units, i.Value, i.Status, i.Schedule, i.Duty, i.VAT}
			if c.Version != 1 {
				fields = append(fields, i.Released, i.Reserved)
			}
			return one(id, fields...)
		}
	case "payment":
		if p := o.Payments[id]; p != nil {
			return one(id, p.Declaration, p.Wire, p.Amount, p.Actor)
		}
	case "delivery":
		if d := o.Deliveries[id]; d != nil {
			return one(id, d.Item, d.Units, d.Status)
		}
	case "summary":
		totals, err := o.Summary(id)
		if err != "" {
			return status(err)
		}
		rows := make(map[string]string, len(totals))
		for site, t := range totals {
			rows[site] = row(t.Duty, t.VAT, t.Penalty, t.Paid, t.Outstanding, t.Released)
		}
		return wire.Result{Code: "ok", Rows: rows}
	default:
		return status("unknown")
	}
	return status("missing")
}
