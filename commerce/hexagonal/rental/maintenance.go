package rental

import "network/application"

type Job struct {
	Asset, SKU                    string
	Units, Amount                 int
	Technician, Status, Inspector string
}

func (r *Register) Work(id, asset, sku, actor string, units, amount int) application.Status {
	if r.Jobs[id] != nil {
		return application.Duplicate
	}
	a := r.Assets[asset]
	if a == nil {
		return application.Missing
	}
	if a.Status != "damaged" {
		return application.Conflict
	}
	if actor == a.Custodian {
		return application.Forbidden
	}
	if units < 1 || units > 1000000 || amount < 1 || amount > 1000000 {
		return application.Invalid
	}
	r.Jobs[id] = &Job{Asset: asset, SKU: sku, Units: units, Amount: amount, Technician: actor, Status: "planned"}
	a.Status = "repairing"
	return application.OK
}

func (r *Register) Secure(id string, parts Parts) application.Status {
	j := r.Jobs[id]
	if j == nil {
		return application.Missing
	}
	if j.Status == "held" {
		return application.OK
	}
	if j.Status != "planned" {
		return application.Conflict
	}
	if s := parts.HoldParts(id, r.Assets[j.Asset].Site, j.SKU, j.Units); s != application.OK {
		return s
	}
	j.Status = "held"
	return application.OK
}

func (r *Register) Install(id, actor string, parts Parts) application.Status {
	j := r.Jobs[id]
	if j == nil {
		return application.Missing
	}
	if j.Status == "fitted" {
		return application.OK
	}
	if j.Status != "held" {
		return application.Conflict
	}
	if actor != j.Technician {
		return application.Forbidden
	}
	if s := parts.IssueParts(id); s != application.OK {
		return s
	}
	j.Status = "fitted"
	return application.OK
}

func (r *Register) Certify(id, actor, kind string) application.Status {
	j := r.Jobs[id]
	if j == nil {
		return application.Missing
	}
	if j.Status != "fitted" {
		return application.Conflict
	}
	a := r.Assets[j.Asset]
	if actor == a.Custodian || actor == j.Technician {
		return application.Forbidden
	}
	switch kind {
	case "pass":
		j.Status = "certified"
		a.clear(r.Today)
	case "fail":
		j.Status, a.Status = "failed", "damaged"
	default:
		return application.Invalid
	}
	j.Inspector = actor
	return application.OK
}
