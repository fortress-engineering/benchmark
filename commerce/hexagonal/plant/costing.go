package plant

import "network/application"

type Variance struct {
	Standard, MaterialDelta, LaborDelta, Actual int
	UnitCost, Remainder, Loss, LateDays         int
}

func (f *Factory) Variance(id string) (Variance, application.Status) {
	j := f.Jobs[id]
	if j == nil {
		return Variance{}, application.Missing
	}
	if j.FinishDay == 0 {
		return Variance{}, application.Conflict
	}
	material := 0
	for _, n := range j.Needs {
		material += n.Cost
	}
	v := Variance{
		Standard:      material + j.StandardLabor,
		MaterialDelta: j.MaterialCost - material,
		LaborDelta:    (j.ActualMinutes - j.ReservedMinutes) * f.Shifts[j.Shift].Rate,
		LateDays:      max(j.FinishDay-j.Due, 0),
	}
	v.Actual = v.Standard + v.MaterialDelta + v.LaborDelta
	if good := j.Quality.Good; good > 0 {
		v.UnitCost, v.Remainder = v.Actual/good, v.Actual%good
	}
	if j.Status == "waste" {
		v.Loss = v.Actual
	}
	return v, application.OK
}
