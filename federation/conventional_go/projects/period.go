package projects

import (
	"strconv"

	"network/wire"
)

type segment struct {
	Base         int
	StartElapsed int
}

type entry struct {
	Opening, Charge, Closing int
}

type statement struct {
	Month, Gross, Expense, Loss, Carrying, Gain int
}

// elapsed counts charges before this one. Rebase both cumulative floors
// at the latest approved assessment, even when undoing and reposting.
func (p *component) depreciation(elapsed int) int {
	amount := p.Segment.Base - p.Residual
	months := p.Life - p.Segment.StartElapsed
	n := elapsed - p.Segment.StartElapsed
	return amount*(n+1)/months - amount*n/months
}

func (p *component) charge(month int) wire.Result {
	if p.Status != "service" {
		return code("conflict")
	}
	if _, posted := p.Entries[month]; posted {
		return code("conflict")
	}
	if p.Pending != "" {
		return code("pending")
	}
	amount := p.depreciation(p.Elapsed)
	p.Entries[month] = entry{Opening: p.Book, Charge: amount, Closing: p.Book - amount}
	p.Book -= amount
	p.Accumulated += amount
	p.Elapsed++
	if p.Elapsed == p.Life {
		p.Status = "mature"
	}
	return code("ok")
}

func (p *component) undo(month int, actor, controller string) wire.Result {
	if p.Status != "service" && p.Status != "mature" {
		return code("conflict")
	}
	e, posted := p.Entries[month]
	if !posted {
		return code("missing")
	}
	if actor != controller {
		return code("denied")
	}
	delete(p.Entries, month)
	p.Book = e.Opening
	p.Accumulated -= e.Charge
	p.Elapsed--
	p.Status = "service"
	return code("ok")
}

func (p *component) schedule(month int) wire.Result {
	if p.Status != "service" && p.Status != "mature" {
		return code("conflict")
	}
	if _, posted := p.Entries[month]; posted {
		month++
	}
	projected := make(map[string]string)
	for elapsed := p.Elapsed; elapsed < p.Life && month <= 1200; elapsed++ {
		projected[strconv.Itoa(month)] = strconv.Itoa(p.depreciation(elapsed))
		month++
	}
	return rows(projected)
}

func (r *register) close(id string) wire.Result {
	if _, exists := r.Seals[id]; exists {
		return code("duplicate")
	}
	s := statement{Month: r.Month}
	for _, v := range r.Assessments {
		if v.Status == "proposed" {
			return code("pending")
		}
		if v.Month == r.Month {
			s.Loss += v.Loss
		}
	}
	for _, p := range r.Parts {
		e, posted := p.Entries[r.Month]
		if p.Status == "service" && !posted {
			return code("incomplete")
		}
		if p.Status == "service" || p.Status == "mature" {
			s.Gross += p.Cost
			s.Carrying += p.Book
		}
		s.Expense += e.Charge
		if p.Sale.Month == r.Month {
			s.Gain += p.Sale.Gain
		}
	}
	if r.Month >= 1200 {
		return code("limit")
	}
	r.Seals[id] = s
	r.Month++
	return code("ok")
}
