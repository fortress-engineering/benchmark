package plant

import "network/application"

type Amounts struct {
	Inventory, Loss, Materials, Labor int
}

type Entry struct {
	Job, Actor string
	Day        int
	Amounts
}

type Statement struct {
	Site          string
	Day, Unposted int
	Amounts
}

func (f *Factory) Post(id, job, actor string) application.Status {
	if _, exists := f.Journal[id]; exists {
		return application.Duplicate
	}
	j := f.Jobs[job]
	if j == nil {
		return application.Missing
	}
	if j.Status != "waste" && j.Status != "stocked" {
		return application.Conflict
	}
	if j.Posting != "" {
		return application.Duplicate
	}
	if !f.independent(j, actor) || actor == j.Quality.Signer {
		return application.Forbidden
	}
	a := Amounts{Materials: j.MaterialCost, Labor: j.ActualMinutes * f.Shifts[j.Shift].Rate}
	if j.Status == "waste" {
		a.Loss = a.Materials + a.Labor
	} else {
		a.Inventory = a.Materials + a.Labor
	}
	f.Journal[id] = Entry{Job: job, Actor: actor, Day: f.Today, Amounts: a}
	j.Posting = id
	return application.OK
}

func (f *Factory) Seal(id, site string) application.Status {
	if _, exists := f.Statements[id]; exists {
		return application.Duplicate
	}
	report := Statement{Site: site, Day: f.Today}
	for _, j := range f.Jobs {
		shift := f.Shifts[j.Shift]
		if shift.Site != site || j.FinishDay == 0 {
			continue
		}
		if j.Posting == "" {
			report.Unposted += j.MaterialCost + j.ActualMinutes*shift.Rate
			continue
		}
		entry := f.Journal[j.Posting]
		report.Inventory += entry.Inventory
		report.Loss += entry.Loss
		report.Materials += entry.Materials
		report.Labor += entry.Labor
	}
	f.Statements[id] = report
	return application.OK
}
