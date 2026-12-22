package depot

import "network/application"

type Recall struct {
	SKU, Site, Status string
	End               int
	Applied           map[string]bool
}

func (d *Depot) Recall(id, sku, site string, day int) application.Status {
	if d.Recalls[id] != nil {
		return application.Duplicate
	}
	if day < d.Today || day > lastDay {
		return application.Invalid
	}
	d.Recalls[id] = &Recall{SKU: sku, Site: site, Status: "active", End: day, Applied: make(map[string]bool)}
	return application.OK
}

func (d *Depot) Lift(id string) application.Status {
	r := d.Recalls[id]
	if r == nil {
		return application.Missing
	}
	if r.Status != "active" {
		return application.Conflict
	}
	r.Status = "lifted"
	return application.OK
}

func (r *Recall) eligible(serial, sku, site string, day int) application.Status {
	if r == nil {
		return application.Missing
	}
	if r.Status != "active" || day > r.End {
		return "expired"
	}
	if r.SKU != sku || r.Site != site {
		return "mismatch"
	}
	if r.Applied[serial] {
		return application.Duplicate
	}
	return application.OK
}
