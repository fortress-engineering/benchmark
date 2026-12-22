package main

import "network/wire"

type qualitySample struct {
	Job, Inspector string
	Units, Defects int
}

func (p *plantState) sampling(job, actor string) (tested, defects int, inspected bool) {
	for _, s := range p.Samples {
		if s.Job == job {
			tested += s.Units
			defects += s.Defects
			inspected = inspected || s.Inspector == actor
		}
	}
	return
}

func (p *plantState) sample(c wire.Command) wire.Result {
	if _, ok := p.Samples[c.ID]; ok {
		return result("duplicate")
	}
	j := p.Jobs[c.Ref]
	if j == nil {
		return result("missing")
	}
	if j.Status != "testing" {
		return result("conflict")
	}
	if c.Actor == j.Planner || c.Actor == p.Shifts[j.Shift].Team {
		return result("forbidden")
	}
	if c.Units <= 0 || c.Tax < 0 || c.Tax > c.Units {
		return result("invalid")
	}
	tested, _, _ := p.sampling(c.Ref, c.Actor)
	if c.Units > j.Yield-tested {
		return result("excess")
	}
	p.Samples[c.ID] = qualitySample{Job: c.Ref, Inspector: c.Actor, Units: c.Units, Defects: c.Tax}
	return result("ok")
}

func (p *plantState) quality(c wire.Command) wire.Result {
	j := p.Jobs[c.ID]
	if j == nil {
		return result("missing")
	}
	tested, defects, inspected := p.sampling(c.ID, c.Actor)
	if c.Op == "quality" {
		return row(c.ID, tested, defects, j.Signer, j.Good, j.stocked())
	}
	if j.Status != "testing" {
		return result("conflict")
	}
	if c.Actor == j.Planner || c.Actor == p.Shifts[j.Shift].Team || inspected {
		return result("forbidden")
	}
	if tested*4 < j.Yield {
		return result("sample")
	}
	j.Signer = c.Actor
	if defects*100 > tested*2 {
		j.Status = "waste"
	} else {
		j.Status = "released"
		j.Good = j.Yield - defects
	}
	return result("ok")
}
