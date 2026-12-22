package rental

import "network/application"

type Class struct {
	SKU                           string
	Life, Cost, Interval, Salvage int
}

type Asset struct {
	Class, Site, Custodian, Status              string
	Acquired, Commission, LastInspection, Meter int
	DisposalDay, Proceeds                       int
	RetiredBy                                   string
}

func (r *Register) Class(id, sku string, life, cost, interval, salvage int) application.Status {
	if r.Classes[id] != nil {
		return application.Duplicate
	}
	if life < 1 || life > 36500 || cost < 1 || cost > 1000000 || interval < 1 || interval > 3650 || salvage < 0 || salvage >= cost {
		return application.Invalid
	}
	r.Classes[id] = &Class{sku, life, cost, interval, salvage}
	return application.OK
}

func (r *Register) Acquire(id, class, site, custodian string) application.Status {
	if r.Assets[id] != nil {
		return application.Duplicate
	}
	if r.Classes[class] == nil {
		return application.Missing
	}
	r.Assets[id] = &Asset{Class: class, Site: site, Custodian: custodian, Status: "requested", Acquired: r.Today}
	return application.OK
}

func (r *Register) Reserve(id string, stock Equipment) application.Status {
	a := r.Assets[id]
	if a == nil {
		return application.Missing
	}
	if a.Status == "held" {
		return application.OK
	}
	if a.Status != "requested" {
		return application.Conflict
	}
	if s := stock.HoldAsset(id, a.Site, r.Classes[a.Class].SKU); s != application.OK {
		return s
	}
	a.Status = "held"
	return application.OK
}

func (r *Register) Commission(id string, stock Equipment) application.Status {
	a := r.Assets[id]
	if a == nil {
		return application.Missing
	}
	if a.Status == "available" {
		return application.OK
	}
	if a.Status != "held" {
		return application.Conflict
	}
	if s := stock.IssueAsset(id); s != application.OK {
		return s
	}
	a.Commission = r.Today
	a.clear(r.Today)
	return application.OK
}

func (r *Register) Retire(id, actor string, proceeds int) application.Status {
	a := r.Assets[id]
	if a == nil {
		return application.Missing
	}
	if a.Status != "available" && a.Status != "damaged" {
		return application.Conflict
	}
	if actor == a.Custodian {
		return application.Forbidden
	}
	if len(r.Calendar(id)) > 0 {
		return "busy"
	}
	if proceeds < 0 || proceeds > 1000000 {
		return application.Invalid
	}
	a.Status, a.DisposalDay, a.Proceeds, a.RetiredBy = "disposed", r.Today, proceeds, actor
	return application.OK
}
