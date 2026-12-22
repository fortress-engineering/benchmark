package rental

import "network/wire"

type valuation struct{ Accumulated, Book, Disposal, Gain int }

func (a *asset) value(class *class, day int) valuation {
	disposed := a.DisposalDay != 0 && day >= a.DisposalDay
	if disposed {
		day = a.DisposalDay
	}
	elapsed := min(day-a.Commission, class.Life)
	accumulated := (class.Cost - class.Salvage) * elapsed / class.Life
	v := valuation{Accumulated: accumulated, Book: class.Cost - accumulated}
	if disposed {
		v.Disposal = a.Proceeds
		v.Gain = a.Proceeds - v.Book
	}
	return v
}

type capital struct {
	Site                                         string
	Day, InService, Cost, Accumulated, TotalGain int
}

func (r *registry) capitalReport(c wire.Command) wire.Result {
	report := r.Snapshots[c.ID]
	if c.Op == "capital" {
		if report == nil {
			return result("missing")
		}
		return row(c.ID, report.Site, report.Day, report.InService, report.Cost, report.Accumulated, report.Cost-report.Accumulated, report.TotalGain)
	}
	if report != nil {
		return result("duplicate")
	}
	report = &capital{Site: c.Site, Day: r.Today}
	for _, a := range r.Assets {
		if a.Site != c.Site || a.Commission == 0 {
			continue
		}
		class := r.Classes[a.Class]
		v := a.value(class, r.Today)
		if a.DisposalDay != 0 {
			report.TotalGain += v.Gain
			continue
		}
		report.InService++
		report.Cost += class.Cost
		report.Accumulated += v.Accumulated
	}
	r.Snapshots[c.ID] = report
	return result("ok")
}

func (r *registry) performance(id string, depreciation int) wire.Result {
	var billed, collected, transferred, labor int
	for _, b := range r.Bookings {
		if b.Asset != id || b.Invoice == nil {
			continue
		}
		billed += b.Invoice.Total
		collected += b.Invoice.Applied + b.Invoice.Paid
		if b.Invoice.Transferred {
			transferred += b.Invoice.Total
		}
	}
	for _, j := range r.Jobs {
		if j.Asset == id && (j.Status == "certified" || j.Status == "failed") {
			labor += j.Labor
		}
	}
	return row(id, billed, collected, transferred, labor, depreciation, billed-labor-depreciation)
}
