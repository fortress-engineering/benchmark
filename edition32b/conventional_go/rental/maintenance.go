package rental

import "network/wire"

type job struct {
	Asset, SKU, Technician, Status, Inspector string
	Units, Labor                              int
}

func (r *registry) planWork(c wire.Command) wire.Result {
	if r.Jobs[c.ID] != nil {
		return result("duplicate")
	}
	a := r.Assets[c.Ref]
	if a == nil {
		return result("missing")
	}
	if a.Status != "damaged" {
		return result("conflict")
	}
	if c.Actor == a.Custodian {
		return result("forbidden")
	}
	if c.Units <= 0 || c.Units > 1_000_000 || c.Amount <= 0 || c.Amount > 1_000_000 {
		return result("invalid")
	}
	r.Jobs[c.ID] = &job{Asset: c.Ref, SKU: c.SKU, Technician: c.Actor, Units: c.Units, Labor: c.Amount, Status: "planned"}
	a.Status = "repairing"
	return result("ok")
}

func (r *registry) maintenance(c wire.Command, call wire.Call) wire.Result {
	if c.Op == "work" {
		return r.planWork(c)
	}
	j := r.Jobs[c.ID]
	if j == nil {
		return result("missing")
	}
	a := r.Assets[j.Asset]
	switch c.Op {
	case "maintenance":
		return row(c.ID, j.Asset, j.SKU, j.Units, j.Labor, j.Technician, j.Status, j.Inspector)
	case "secure":
		if j.Status == "held" {
			return result("ok")
		}
		if j.Status != "planned" {
			return result("conflict")
		}
		if reply := reserveStock(call, "L~P~"+c.ID, a.Site, j.SKU, j.Units); reply.Code != "ok" {
			return reply
		}
		j.Status = "held"
	case "install":
		if j.Status == "fitted" {
			return result("ok")
		}
		if j.Status != "held" {
			return result("conflict")
		}
		if c.Actor != j.Technician {
			return result("forbidden")
		}
		if reply := dispatchStock(call, "L~P~"+c.ID); reply.Code != "ok" {
			return reply
		}
		j.Status = "fitted"
	case "certify":
		if j.Status != "fitted" {
			return result("conflict")
		}
		if c.Actor == a.Custodian || c.Actor == j.Technician {
			return result("forbidden")
		}
		switch c.Kind {
		case "pass":
			j.Status = "certified"
			a.clearInspection(r.Today)
		case "fail":
			j.Status, a.Status = "failed", "damaged"
		default:
			return result("invalid")
		}
		j.Inspector = c.Actor
	}
	return result("ok")
}
