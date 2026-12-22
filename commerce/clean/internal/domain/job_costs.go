package domain

type Variance struct {
	Standard, MaterialDelta, LaborDelta, Actual int
	UnitCost, Remainder, Loss, LateDays         int
}

func (j Job) ActualCost() int { return j.MaterialCost + j.ActualMinutes*j.Rate }

func (j Job) Variance() (Variance, Fault) {
	if j.FinishDay == 0 {
		return Variance{}, Conflict
	}
	material := 0
	for _, line := range j.Requirements {
		material += line.Cost
	}
	v := Variance{
		Standard:      material + j.ReservedMinutes*j.Rate,
		MaterialDelta: j.MaterialCost - material,
		LaborDelta:    (j.ActualMinutes - j.ReservedMinutes) * j.Rate,
		Actual:        j.ActualCost(), LateDays: max(0, j.FinishDay-j.Due),
	}
	if n := j.Inspection.Good; n > 0 {
		v.UnitCost, v.Remainder = v.Actual/n, v.Actual%n
	}
	if j.Status == "waste" {
		v.Loss = v.Actual
	}
	return v, ""
}

type FactoryAccounts struct{ Inventory, Loss, Materials, Labor int }
type JobEntry struct {
	Job, Actor string
	Day        int
	FactoryAccounts
}

func (j *Job) Post(id, ref, actor, team string, today int) (*JobEntry, Fault) {
	if j.Status != "stocked" && j.Status != "waste" {
		return nil, Conflict
	}
	if j.Entry != "" {
		return nil, "duplicate"
	}
	if actor == j.Planner || actor == team || actor == j.Inspection.Signer {
		return nil, Forbidden
	}
	e := &JobEntry{Job: ref, Actor: actor, Day: today}
	e.Materials, e.Labor = j.MaterialCost, j.ActualMinutes*j.Rate
	if j.Status == "waste" {
		e.Loss = j.ActualCost()
	} else {
		e.Inventory = j.ActualCost()
	}
	j.Entry = id
	return e, ""
}

type FactoryStatement struct {
	Site          string
	Day, Unposted int
	FactoryAccounts
}

func (s *FactoryStatement) Include(j Job, e *JobEntry) {
	if e != nil {
		s.Inventory += e.Inventory
		s.Loss += e.Loss
		s.Materials += e.Materials
		s.Labor += e.Labor
	} else if j.FinishDay != 0 {
		s.Unposted += j.ActualCost()
	}
}
