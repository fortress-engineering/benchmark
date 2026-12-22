package main

import (
	"fmt"
	"network/decision"
	"network/wire"
)

func (o rentalOffice) read(c wire.Command) (wire.Result, bool) {
	id := c.ID
	r, accounts := o.Register, o.Accounts
	a := r.Assets[id]
	switch c.Op {
	case "asset":
		if a != nil {
			base := fmt.Sprintf("%s:%s:%s:%s:%d", a.Class, a.Site, a.Custodian, a.Status, a.Commission)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d:%d", base, a.LastInspection, a.Meter, a.DisposalDay), true
		}
	case "value":
		v, d := r.Value(id, c.Day, o.Today)
		if d != decision.OK {
			return answer(d), true
		}
		return row(id, "%d:%d:%d:%d:%d", v.Cost, v.Accumulated, v.Book, v.Disposal, v.Gain), true
	case "capital":
		if s, ok := r.Statements[id]; ok {
			return row(id, "%s:%d:%d:%d:%d:%d:%d", s.Site, s.Day, s.InService, s.Cost, s.Accumulated, s.Cost-s.Accumulated, s.TotalGain), true
		}
	case "wallet":
		if w := accounts.Renters[id]; w != nil {
			return row(id, "%s:%d:%d:%d:%d:%d:%d", w.Buyer, w.Insurance, w.Ceiling, w.Escrow, w.Held, w.Available(), accounts.Owed(id)), true
		}
	case "find":
		f, d := o.Find(r, c.Ref, c.Site, c.Day, c.Units, o.Today)
		if d != decision.OK {
			return answer(d), true
		}
		return row(c.Ref, "%s:%d:%d:%d", f.Asset, f.Meter, f.End, f.Security), true
	case "booking":
		if b := o.Bookings[id]; b != nil {
			return row(id, "%s:%s:%s:%d:%d:%d:%s:%d:%d", b.Asset, b.Tariff, b.Renter, b.Start, b.End, b.Security, b.Status, b.Picked, b.Returned), true
		}
	case "calendar":
		if a != nil {
			rows := map[string]string{}
			for key, b := range o.Active(id) {
				rows[key] = fmt.Sprintf("%d:%d:%s", b.Start, b.End, b.Status)
			}
			return wire.Result{Code: "ok", Rows: rows}, true
		}
	case "invoice":
		if d := o.Bookings[id].Require("assessed"); d != decision.OK {
			return answer(d), true
		}
		i := accounts.Invoices[id]
		base := fmt.Sprintf("%d:%d:%d:%d:%d:%d", i.Hire, i.Late, i.Usage, i.Damage, i.Total(), i.Applied)
		if c.Version == 1 {
			return row(id, "%s", base), true
		}
		return row(id, "%s:%d:%d", base, i.Paid, i.Owed()), true
	case "lien":
		if accounts.Renters[id] != nil {
			rows := map[string]string{}
			for key, i := range accounts.Invoices {
				if i.Renter == id && i.Owed() > 0 {
					rows[key] = fmt.Sprintf("%d:%d", i.Owed(), o.Today-i.Returned)
				}
			}
			return wire.Result{Code: "ok", Rows: rows}, true
		}
	case "maintenance":
		if j := r.Jobs[id]; j != nil {
			return row(id, "%s:%s:%d:%d:%s:%s:%s", j.Asset, j.SKU, j.Units, j.Labor, j.Technician, j.Status, optional(j.Inspector)), true
		}
	case "performance":
		v, d := r.Value(id, o.Today, o.Today)
		if d != decision.OK {
			return answer(d), true
		}
		cost := r.ServiceCost(id)
		sales := accounts.Revenue(id)
		return row(id, "%d:%d:%d:%d:%d:%d", sales.Billed, sales.Collected, sales.Transferred, cost, v.Accumulated, sales.Billed-cost-v.Accumulated), true
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
