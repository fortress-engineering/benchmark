package application

import "network/internal/domain"

func (r *Rental) maintain(c Command, stock RentalStock) domain.Fault {
	job := r.Jobs[c.ID]
	switch c.Op {
	case "inspect":
		a := r.Assets[c.ID]
		if a == nil {
			return missing
		}
		return a.Inspect(c.Actor, c.Kind, r.Today)
	case "work":
		if job != nil {
			return duplicate
		}
		a := r.Assets[c.Ref]
		if a == nil {
			return missing
		}
		job = &domain.AssetRepair{Asset: c.Ref, SKU: c.SKU, Units: c.Units, Labor: c.Amount, Technician: c.Actor}
		if f := a.StartRepair(job); f != "" {
			return f
		}
		r.Jobs[c.ID] = job
		return ""
	}
	if job == nil {
		return missing
	}
	a := r.Assets[job.Asset]
	parts := "P~" + c.ID
	switch c.Op {
	case "secure":
		if job.Status == "held" {
			return ""
		}
		if job.Status != "planned" {
			return domain.Conflict
		}
		if f := holdRentalStock(stock, parts, a.Site, job.SKU, job.Units); f != "" {
			return f
		}
		job.Status = "held"
	case "install":
		if job.Status == "fitted" {
			return ""
		}
		if job.Status != "held" {
			return domain.Conflict
		}
		if job.Technician != c.Actor {
			return domain.Forbidden
		}
		if f := dispatchRentalStock(stock, parts); f != "" {
			return f
		}
		job.Status = "fitted"
	case "certify":
		return job.Certify(a, c.Actor, c.Kind, r.Today)
	}
	return ""
}
