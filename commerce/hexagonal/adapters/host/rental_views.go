package host

import (
	"fmt"

	"network/application"
	"network/rental"
	"network/wire"
)

func rentalView(r *rental.Register, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "asset":
		if a := r.Assets[id]; a != nil {
			fields := []any{a.Class, a.Site, a.Custodian, a.Status, a.Commission}
			if c.Version != 1 {
				fields = append(fields, a.LastInspection, a.Meter, a.DisposalDay)
			}
			return row(id, fields...)
		}
	case "value":
		v, s := r.Value(id, c.Day)
		if s != application.OK {
			return reply(s)
		}
		return row(id, v.Cost, v.Accumulated, v.Book, v.Disposal, v.Gain)
	case "capital":
		if v, ok := r.Capital[id]; ok {
			return row(id, v.Site, v.Day, v.InService, v.Cost, v.Accumulated, v.Book(), v.TotalGain)
		}
	case "wallet":
		if w := r.Renters[id]; w != nil {
			return row(id, w.Buyer, w.Insurance, w.Ceiling, w.Escrow, w.Held, w.Available(), w.Owed)
		}
	case "find":
		v, s := r.Find(c.Ref, c.Site, c.Day, c.Units)
		if s != application.OK {
			return reply(s)
		}
		return row(c.Ref, v.Asset, v.Meter, v.End, v.Security)
	case "booking":
		if b := r.Bookings[id]; b != nil {
			return row(id, b.Asset, b.Tariff, b.Renter, b.Start, b.End, b.Security, b.Status, b.Picked, b.Returned)
		}
	case "calendar":
		if r.Assets[id] != nil {
			rows := make(map[string]string)
			for key, v := range r.Calendar(id) {
				rows[key] = fmt.Sprintf("%d:%d:%s", v.Start, v.End, v.Status)
			}
			return wire.Result{Code: "ok", Rows: rows}
		}
	case "invoice":
		i, s := r.Invoice(id)
		if s != application.OK {
			return reply(s)
		}
		fields := []any{i.Hire, i.Late, i.Usage, i.Damage, i.Total(), i.Applied}
		if c.Version != 1 {
			fields = append(fields, i.Paid, i.Owed())
		}
		return row(id, fields...)
	case "lien":
		if r.Renters[id] != nil {
			rows := make(map[string]string)
			for key, v := range r.Liens(id) {
				rows[key] = fmt.Sprintf("%d:%d", v.Owed, v.Days)
			}
			return wire.Result{Code: "ok", Rows: rows}
		}
	case "maintenance":
		if j := r.Jobs[id]; j != nil {
			return row(id, j.Asset, j.SKU, j.Units, j.Amount, j.Technician, j.Status, j.Inspector)
		}
	case "performance":
		p, s := r.Performance(id)
		if s != application.OK {
			return reply(s)
		}
		return row(id, p.Billed, p.Collected, p.Transferred, p.ServiceCost, p.Depreciation, p.Net())
	}
	return reply(application.Missing)
}
