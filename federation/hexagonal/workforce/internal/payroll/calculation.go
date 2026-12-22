package payroll

import "sort"

type Slip struct {
	Worked, Overtime, Holiday       int
	Gross, Withheld, Paid, Reserved int64
}

func (s Slip) Net() int64         { return s.Gross - s.Withheld }
func (s Slip) Outstanding() int64 { return s.Net() - s.Paid }

func calculate(work []*Contribution, election Election) *Slip {
	// Approved intervals for this worker are disjoint, so ordering intervals
	// orders all hours. The threshold and rate can change between shifts.
	sort.Slice(work, func(i, j int) bool { return work[i].Start < work[j].Start })
	var slip Slip
	for _, c := range work {
		wage := int64(c.Wage)
		for _, flag := range c.Flags {
			slip.Worked++
			slip.Gross += wage
			if slip.Worked > c.Contract {
				slip.Overtime++
				slip.Gross += (wage + 1) / 2
			}
			if flag == '1' {
				slip.Holiday++
				slip.Gross += wage
			}
		}
	}
	taxable := max(slip.Gross-int64(election.Allowance), 0)
	slip.Withheld = (taxable*int64(election.Rate) + 5000) / 10000
	return &slip
}

func (l *Ledger) Calculate(id string) string {
	r := l.Runs[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "collecting" {
		return "conflict"
	}
	groups := make(map[string][]*Contribution)
	for _, c := range l.Sources {
		if c.Run == id && c.Status == "included" {
			if l.Profiles[c.Identity].Status != "active" {
				return "blocked"
			}
			groups[c.Identity] = append(groups[c.Identity], c)
		}
	}
	if len(groups) == 0 {
		return "empty"
	}
	slips := make(map[string]*Slip, len(groups))
	for identity, work := range groups {
		slips[identity] = calculate(work, l.Profiles[identity].Election)
	}
	r.Slips, r.Status = slips, "calculated"
	return "ok"
}

func (l *Ledger) Reopen(id string) string {
	r := l.Runs[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "calculated" {
		return "conflict"
	}
	r.Slips, r.Status = nil, "collecting"
	return "ok"
}

func (l *Ledger) Void(id string) string {
	r := l.Runs[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "collecting" && r.Status != "calculated" {
		return "conflict"
	}
	r.Status = "void"
	return "ok"
}

func (l *Ledger) Slip(run, identity string) *Slip {
	if r := l.Runs[run]; r != nil {
		return r.Slips[identity]
	}
	return nil
}

type Totals struct{ Gross, Withheld, Paid, Reserved int64 }

func (t Totals) Outstanding() int64 { return t.Gross - t.Withheld - t.Paid }

func (r *Run) Totals() Totals {
	var t Totals
	for _, slip := range r.Slips {
		t.Gross += slip.Gross
		t.Withheld += slip.Withheld
		t.Paid += slip.Paid
		t.Reserved += slip.Reserved
	}
	return t
}
