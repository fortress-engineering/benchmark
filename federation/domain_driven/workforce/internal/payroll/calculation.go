package payroll

import "sort"

type slip struct {
	Hours, Overtime, Holidays            int
	Gross, Withheld, Net, Paid, Reserved int64
}

// Approved attendance for a single worker cannot overlap. Sorting by
// first hour therefore orders the hours even when terms vary midweek.
func (e election) calculate(periods []work) *slip {
	sort.Slice(periods, func(i, j int) bool { return periods[i].Start < periods[j].Start })
	s := new(slip)
	for _, w := range periods {
		for _, flag := range w.Flags {
			s.Hours++
			s.Gross += w.Wage
			if s.Hours > w.Contracted {
				s.Overtime++
				s.Gross += (w.Wage + 1) / 2
			}
			if flag == '1' {
				s.Holidays++
				s.Gross += w.Wage
			}
		}
	}
	taxable := max(s.Gross-e.Allowance, 0)
	s.Withheld = (taxable*e.Rate + 5000) / 10000
	s.Net = s.Gross - s.Withheld
	return s
}

func (r *run) calculate(profiles map[string]*profile) string {
	if r == nil {
		return "missing"
	}
	if r.Status != "collecting" {
		return "conflict"
	}
	byIdentity := map[string][]work{}
	for _, c := range r.Contributions {
		if c.Status == "included" {
			id := c.Work.Identity
			if profiles[id].Status != "active" {
				return "blocked"
			}
			byIdentity[id] = append(byIdentity[id], c.Work)
		}
	}
	if len(byIdentity) == 0 {
		return "empty"
	}
	slips := map[string]*slip{}
	for id, periods := range byIdentity {
		slips[id] = profiles[id].Election.calculate(periods)
	}
	r.Slips, r.Status = slips, "calculated"
	return ""
}

func (r *run) reopen() string {
	if r == nil {
		return "missing"
	}
	if r.Status != "calculated" {
		return "conflict"
	}
	r.Slips, r.Status = nil, "collecting"
	return ""
}

func (r *run) void() string {
	if r == nil {
		return "missing"
	}
	if r.Status != "collecting" && r.Status != "calculated" {
		return "conflict"
	}
	r.Status = "void"
	return ""
}

func (r *run) submit() string {
	if r == nil {
		return "missing"
	}
	if r.Status != "calculated" {
		return "conflict"
	}
	r.Status = "submitted"
	return ""
}

type authorization struct {
	Run, Unit, Mandate, Approver string
	Count                        int
}

func (r *run) authorize(id, unit, mandate, actor string, sign func(authorization) string) string {
	if r == nil {
		return "missing"
	}
	if r.Status != "submitted" {
		return "conflict"
	}
	if actor == r.Preparer {
		return "separation"
	}
	if code := sign(authorization{id, unit, mandate, actor, len(r.Slips)}); code != "" {
		return code
	}
	r.Status = "authorized"
	return ""
}
