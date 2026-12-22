package domain

type Sample struct {
	Job, Inspector  string
	Tested, Defects int
}

type Inspection struct {
	Tested, Defects, Good, Stocked int
	Signer                         string
	Inspectors                     map[string]bool
}

func (j *Job) Sample(s Sample, team string) Fault {
	if j.Status != "testing" {
		return Conflict
	}
	if s.Inspector == j.Planner || s.Inspector == team {
		return Forbidden
	}
	if s.Tested <= 0 || s.Defects < 0 || s.Defects > s.Tested {
		return Invalid
	}
	q := &j.Inspection
	if s.Tested > j.Yield-q.Tested {
		return "excess"
	}
	if q.Inspectors == nil {
		q.Inspectors = make(map[string]bool)
	}
	q.Inspectors[s.Inspector] = true
	q.Tested += s.Tested
	q.Defects += s.Defects
	return ""
}

func (j *Job) Verdict(actor, team string) Fault {
	if j.Status != "testing" {
		return Conflict
	}
	q := &j.Inspection
	if actor == j.Planner || actor == team || q.Inspectors[actor] {
		return Forbidden
	}
	if 4*q.Tested < j.Yield {
		return "sample"
	}
	q.Signer = actor
	if 100*q.Defects > 2*q.Tested {
		j.Status = "waste"
	} else {
		j.Status = "released"
		q.Good = j.Yield - q.Defects
	}
	return ""
}
