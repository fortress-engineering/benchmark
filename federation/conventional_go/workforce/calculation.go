package workforce

import (
	"fmt"
	"sort"

	"network/wire"
)

type slip struct {
	Hours, Overtime, Holidays       int
	Gross, Withheld, Paid, Reserved int64
}

func (s *slip) net() int64         { return s.Gross - s.Withheld }
func (s *slip) outstanding() int64 { return s.net() - s.Paid }

func (s *slip) projection(identity string, version int) wire.Result {
	value := fmt.Sprintf("%d:%d:%d:%d:%d:%d", s.Hours, s.Overtime, s.Holidays, s.Gross, s.Withheld, s.net())
	if version != 1 {
		value += fmt.Sprintf(":%d:%d", s.Paid, s.outstanding())
	}
	return rows(map[string]string{identity: value})
}

func (p *payroll) calculate(id string, r *run) wire.Result {
	groups := map[string][]*contribution{}
	for _, item := range p.Contributions {
		if item.Run != id || item.Status != "included" {
			continue
		}
		if p.Profiles[item.Identity].Status != "active" {
			return result("blocked")
		}
		groups[item.Identity] = append(groups[item.Identity], item)
	}
	if len(groups) == 0 {
		return result("empty")
	}
	slips := make(map[string]*slip, len(groups))
	for identity, items := range groups {
		slips[identity] = calculateSlip(items, p.Profiles[identity])
	}
	r.Slips, r.Status = slips, "calculated"
	return result("ok")
}

func calculateSlip(items []*contribution, prof *profile) *slip {
	// Approved intervals for a worker never overlap. Each carries its own
	// frozen threshold, while the hour ordinal spans the entire run.
	sort.Slice(items, func(i, j int) bool { return items[i].Start < items[j].Start })
	s := &slip{}
	for _, item := range items {
		for _, flag := range item.Flags {
			s.Hours++
			s.Gross += item.Wage
			if s.Hours > item.Hours {
				s.Overtime++
				s.Gross += (item.Wage + 1) / 2
			}
			if flag == '1' {
				s.Holidays++
				s.Gross += item.Wage
			}
		}
	}
	taxable := max(0, s.Gross-prof.Allowance)
	s.Withheld = (taxable*prof.Rate + 5000) / 10000
	return s
}

type totals struct{ Gross, Withheld, Paid, Reserved int64 }

func (r *run) totals() totals {
	var t totals
	for _, s := range r.Slips {
		t.Gross += s.Gross
		t.Withheld += s.Withheld
		t.Paid += s.Paid
		t.Reserved += s.Reserved
	}
	return t
}
