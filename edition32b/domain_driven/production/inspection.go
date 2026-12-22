package production

import "network/decision"

type Sample struct {
	Inspector      string
	Units, Defects int
}

type Inspection struct {
	Samples               map[string]Sample
	Tested, Defects, Good int
	Signer                string
}

func (j *Job) independent(actor string) decision.Code {
	if d := j.require("testing"); d != decision.OK {
		return d
	}
	if actor == j.Planner || actor == j.Team {
		return decision.Forbidden
	}
	return decision.OK
}

func (f Floor) Sample(id, job string, sample Sample) decision.Code {
	if _, exists := f.SampleJob[id]; exists {
		return decision.Duplicate
	}
	j := f.Jobs[job]
	if d := j.independent(sample.Inspector); d != decision.OK {
		return d
	}
	if sample.Units < 1 || sample.Defects < 0 || sample.Defects > sample.Units {
		return decision.Invalid
	}
	q := &j.Inspection
	if sample.Units > j.Yield-q.Tested {
		return "excess"
	}
	q.Samples[id] = sample
	q.Tested += sample.Units
	q.Defects += sample.Defects
	f.SampleJob[id] = job
	return decision.OK
}

func (j *Job) Verdict(actor string) decision.Code {
	if d := j.independent(actor); d != decision.OK {
		return d
	}
	q := &j.Inspection
	for _, s := range q.Samples {
		if s.Inspector == actor {
			return decision.Forbidden
		}
	}
	if 4*q.Tested < j.Yield {
		return "sample"
	}
	q.Signer = actor
	if 100*q.Defects > 2*q.Tested {
		j.Status = "waste"
	} else {
		q.Good = j.Yield - q.Defects
		j.Status = "released"
	}
	return decision.OK
}
