package payroll

// A register assigns global identities to profiles, runs, and their child
// records. A run owns its contributions, slips, and remittances as a unit.
type register struct {
	Profiles map[string]*profile
	Runs     map[string]*run
}

func New() *register {
	return &register{Profiles: map[string]*profile{}, Runs: map[string]*run{}}
}

type election struct {
	Rate, Allowance int64
}

func (e election) valid() bool {
	return e.Rate >= 0 && e.Rate <= 10000 && e.Allowance >= 0 && e.Allowance <= 1000000
}

type profile struct {
	Worker, Status string
	Election       election
}

func (b *register) enroll(identity, worker string, e election, find func(string) (string, string)) string {
	if b.Profiles[identity] != nil {
		return "duplicate"
	}
	known, code := find(worker)
	if code != "" {
		return code
	}
	if known != identity {
		return "mismatch"
	}
	if !e.valid() {
		return "invalid"
	}
	b.Profiles[identity] = &profile{Worker: worker, Status: "active", Election: e}
	return ""
}

func (p *profile) change(e election) string {
	if p == nil {
		return "missing"
	}
	if p.Status != "active" {
		return "conflict"
	}
	if !e.valid() {
		return "invalid"
	}
	p.Election = e
	return ""
}

func (p *profile) setStatus(from, to string) string {
	if p == nil {
		return "missing"
	}
	if p.Status != from {
		return "conflict"
	}
	p.Status = to
	return ""
}

type run struct {
	Company, Preparer, Status string
	Week                      int
	Contributions             map[string]*contribution
	Slips                     map[string]*slip
	Payments                  map[string]*remittance
}

func (b *register) start(id, company string, week int, preparer string) string {
	if b.Runs[id] != nil {
		return "duplicate"
	}
	if week < 1 || week > 5953 {
		return "invalid"
	}
	for _, r := range b.Runs {
		if r.Company == company && r.Week == week && r.Status != "void" {
			return "duplicate"
		}
	}
	b.Runs[id] = &run{Company: company, Week: week, Preparer: preparer, Status: "collecting",
		Contributions: map[string]*contribution{}, Payments: map[string]*remittance{}}
	return ""
}

// attendance represents evidence supplied by the roster. The work copied
// into a contribution belongs to payroll and covers one pay period only.
type attendance struct {
	Company, Worker string
	Work            work
}

type work struct {
	Identity   string
	Start, End int
	Wage       int64
	Contracted int
	Flags      string
}

func (w work) inWeek(week int) (work, bool) {
	start := 1 + (week-1)*168
	first, last := max(start, w.Start), min(start+168, w.End)
	if first >= last {
		return work{}, false
	}
	w.Flags = w.Flags[first-w.Start : last-w.Start]
	w.Start, w.End = first, last
	return w, true
}

type contribution struct {
	Shift, Status string
	Work          work
}

func (b *register) source(id string) (string, *contribution) {
	for key, r := range b.Runs {
		if c := r.Contributions[id]; c != nil {
			return key, c
		}
	}
	return "", nil
}

func (b *register) importShift(id, runID, shift string, fetch func(string) (attendance, string)) string {
	if _, c := b.source(id); c != nil {
		return "duplicate"
	}
	r := b.Runs[runID]
	if r == nil {
		return "missing"
	}
	return r.include(id, shift, b.Profiles, fetch)
}

func (r *run) include(id, shift string, profiles map[string]*profile, fetch func(string) (attendance, string)) string {
	if r.Status != "collecting" {
		return "conflict"
	}
	for _, c := range r.Contributions {
		if c.Shift == shift && c.Status == "included" {
			return "duplicate"
		}
	}
	a, code := fetch(shift)
	if code != "" {
		return code
	}
	if a.Company != r.Company {
		return "mismatch"
	}
	w, ok := a.Work.inWeek(r.Week)
	if !ok {
		return "outside"
	}
	p := profiles[w.Identity]
	if p == nil {
		return "missing"
	}
	if p.Worker != a.Worker {
		return "mismatch"
	}
	r.Contributions[id] = &contribution{Shift: shift, Status: "included", Work: w}
	return ""
}

func (b *register) drop(id string) string {
	key, c := b.source(id)
	if c == nil {
		return "missing"
	}
	if c.Status != "included" || b.Runs[key].Status != "collecting" {
		return "conflict"
	}
	c.Status = "removed"
	return ""
}

type hourTotals struct{ Worked, Holiday int }
type comparison struct{ Match, Absent, Unexpected, Different int }

func (r *run) verify(identity string, expected map[string]hourTotals) comparison {
	var result comparison
	for _, c := range r.Contributions {
		w := c.Work
		if c.Status != "included" || w.Identity != identity {
			continue
		}
		holiday := 0
		for _, flag := range w.Flags {
			if flag == '1' {
				holiday++
			}
		}
		want, ok := expected[c.Shift]
		switch {
		case !ok:
			result.Unexpected++
		case want == (hourTotals{w.End - w.Start, holiday}):
			result.Match++
		default:
			result.Different++
		}
	}
	result.Absent = len(expected) - result.Match - result.Different
	return result
}
