// Package model defines the payroll ledger's financial rules.
package model

import (
	"sort"
	"strings"
)

type Election struct {
	Rate, Allowance int64
}

func (e Election) Valid() bool {
	return e.Rate >= 0 && e.Rate <= 10000 && e.Allowance >= 0 && e.Allowance <= 1000000
}

type Profile struct {
	Worker, Status string
	Election
}

type Work struct {
	Identity   string
	Start, End int
	Wage       int64
	Hours      int
	Flags      string
}

func (w Work) InWeek(week int) (Work, bool) {
	from, to := max(w.Start, 1+(week-1)*168), min(w.End, 1+week*168)
	if from >= to {
		return Work{}, false
	}
	w.Flags = w.Flags[from-w.Start : to-w.Start]
	w.Start, w.End = from, to
	return w, true
}

type Counts struct{ Hours, Holidays int }

func (w Work) Counts() Counts { return Counts{w.End - w.Start, strings.Count(w.Flags, "1")} }

type Contribution struct {
	Run, Shift, Status string
	Work
}

type Slip struct {
	Hours, Overtime, Holidays int
	Gross, Withheld, Paid     int64
}

func (s Slip) Net() int64         { return s.Gross - s.Withheld }
func (s Slip) Outstanding() int64 { return s.Net() - s.Paid }

// Calculate consumes one worker's disjoint, week-clipped intervals. The
// ordinal carries across changes to terms but the threshold does not.
func Calculate(work []Work, e Election) *Slip {
	sort.Slice(work, func(i, j int) bool { return work[i].Start < work[j].Start })
	s := &Slip{}
	for _, w := range work {
		for _, flag := range w.Flags {
			s.Hours++
			s.Gross += w.Wage
			if s.Hours > w.Hours {
				s.Overtime++
				s.Gross += (w.Wage + 1) / 2
			}
			if flag == '1' {
				s.Holidays++
				s.Gross += w.Wage
			}
		}
	}
	s.Withheld = (max(0, s.Gross-e.Allowance)*e.Rate + 5000) / 10000
	return s
}
