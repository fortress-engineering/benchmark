package rental

import "network/wire"

type class struct {
	SKU                           string
	Life, Cost, Interval, Salvage int
}

type asset struct {
	Class, Site, Custodian, Status              string
	Acquired, Commission, LastInspection, Meter int
	DisposalDay, Proceeds                       int
}

func (r *registry) equipment(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "class":
		if r.Classes[c.ID] != nil {
			return result("duplicate")
		}
		if c.Units < 1 || c.Units > 36500 || c.Amount < 1 || c.Amount > 1_000_000 || c.Day < 1 || c.Day > 3650 || c.Tax < 0 || c.Tax >= c.Amount {
			return result("invalid")
		}
		r.Classes[c.ID] = &class{SKU: c.SKU, Life: c.Units, Cost: c.Amount, Interval: c.Day, Salvage: c.Tax}
		return result("ok")
	case "acquire":
		if r.Assets[c.ID] != nil {
			return result("duplicate")
		}
		if r.Classes[c.Ref] == nil {
			return result("missing")
		}
		r.Assets[c.ID] = &asset{Class: c.Ref, Site: c.Site, Custodian: c.Actor, Acquired: r.Today, Status: "requested"}
		return result("ok")
	}
	a := r.Assets[c.ID]
	if a == nil {
		return result("missing")
	}
	class := r.Classes[a.Class]
	switch c.Op {
	case "reserve":
		if a.Status == "held" {
			return result("ok")
		}
		if a.Status != "requested" {
			return result("conflict")
		}
		if reply := reserveStock(call, "L~"+c.ID, a.Site, class.SKU, 1); reply.Code != "ok" {
			return reply
		}
		a.Status = "held"
	case "commission":
		if a.Status == "available" {
			return result("ok")
		}
		if a.Status != "held" {
			return result("conflict")
		}
		if reply := dispatchStock(call, "L~"+c.ID); reply.Code != "ok" {
			return reply
		}
		a.Commission = r.Today
		a.clearInspection(r.Today)
	case "retire":
		if a.Status != "available" && a.Status != "damaged" {
			return result("conflict")
		}
		if c.Actor == a.Custodian {
			return result("forbidden")
		}
		if r.overlaps(c.ID, 1, lastDay, nil) {
			return result("busy")
		}
		if c.Amount < 0 || c.Amount > 1_000_000 {
			return result("invalid")
		}
		a.Status, a.DisposalDay, a.Proceeds = "disposed", r.Today, c.Amount
	case "asset":
		if c.Version == 1 {
			return row(c.ID, a.Class, a.Site, a.Custodian, a.Status, a.Commission)
		}
		return row(c.ID, a.Class, a.Site, a.Custodian, a.Status, a.Commission, a.LastInspection, a.Meter, a.DisposalDay)
	case "inspect":
		return a.inspect(c, r.Today)
	case "value":
		if a.Commission == 0 {
			return result("conflict")
		}
		if c.Day < a.Commission || c.Day > r.Today {
			return result("invalid")
		}
		v := a.value(class, c.Day)
		return row(c.ID, class.Cost, v.Accumulated, v.Book, v.Disposal, v.Gain)
	case "performance":
		if a.Commission == 0 {
			return result("conflict")
		}
		return r.performance(c.ID, a.value(class, r.Today).Accumulated)
	}
	return result("ok")
}
