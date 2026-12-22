package equipment

import "network/decision"

type Job struct {
	Asset, SKU, Technician, Inspector, Status string
	Units, Labor                              int
}

func (r Register) Plan(id, serial, sku, tech string, units, labor int) decision.Code {
	if r.Jobs[id] != nil {
		return decision.Duplicate
	}
	a := r.Assets[serial]
	if a == nil {
		return decision.Missing
	}
	if a.Status != "damaged" {
		return decision.Conflict
	}
	if tech == a.Custodian {
		return decision.Forbidden
	}
	if units < 1 || units > 1000000 || labor < 1 || labor > 1000000 {
		return decision.Invalid
	}
	r.Jobs[id] = &Job{Asset: serial, SKU: sku, Technician: tech, Units: units, Labor: labor, Status: "planned"}
	a.Status = "repairing"
	return decision.OK
}

func (r Register) Secure(id string, parts Stock) decision.Code {
	j := r.Jobs[id]
	if j == nil {
		return decision.Missing
	}
	if j.Status == "held" {
		return decision.OK
	}
	if j.Status != "planned" {
		return decision.Conflict
	}
	if d := parts.Reserve(id, r.Assets[j.Asset].Site, j.SKU, j.Units); d != decision.OK {
		return d
	}
	j.Status = "held"
	return decision.OK
}

func (j *Job) Install(id, actor string, parts Stock) decision.Code {
	if j == nil {
		return decision.Missing
	}
	if j.Status == "fitted" {
		return decision.OK
	}
	if j.Status != "held" {
		return decision.Conflict
	}
	if actor != j.Technician {
		return decision.Forbidden
	}
	if d := parts.Dispatch(id); d != decision.OK {
		return d
	}
	j.Status = "fitted"
	return decision.OK
}

func (r Register) Certify(id, actor, kind string, day int) decision.Code {
	j := r.Jobs[id]
	if j == nil {
		return decision.Missing
	}
	if j.Status != "fitted" {
		return decision.Conflict
	}
	a := r.Assets[j.Asset]
	if actor == a.Custodian || actor == j.Technician {
		return decision.Forbidden
	}
	switch kind {
	case "pass":
		j.Status = "certified"
		a.clear(day)
	case "fail":
		j.Status = "failed"
		a.Status = "damaged"
	default:
		return decision.Invalid
	}
	j.Inspector = actor
	return decision.OK
}

func (r Register) ServiceCost(serial string) int {
	total := 0
	for _, j := range r.Jobs {
		if j.Asset == serial && (j.Status == "certified" || j.Status == "failed") {
			total += j.Labor
		}
	}
	return total
}
