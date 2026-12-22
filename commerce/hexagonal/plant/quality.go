package plant

import "network/application"

type Sample struct {
	Job, Inspector string
	Units, Defects int
}

type Quality struct {
	Tested, Defects, Good, Stocked int
	Signer                         string
}

func (f *Factory) independent(j *Job, actor string) bool {
	return actor != j.Planner && actor != f.Shifts[j.Shift].Team
}

func (f *Factory) Sample(id, job, inspector string, units, defects int) application.Status {
	if _, exists := f.Samples[id]; exists {
		return application.Duplicate
	}
	j := f.Jobs[job]
	if s := j.require("testing"); s != application.OK {
		return s
	}
	if !f.independent(j, inspector) {
		return application.Forbidden
	}
	if units <= 0 || defects < 0 || defects > units {
		return application.Invalid
	}
	if units > j.Yield-j.Quality.Tested {
		return "excess"
	}
	j.Quality.Tested += units
	j.Quality.Defects += defects
	f.Samples[id] = Sample{Job: job, Inspector: inspector, Units: units, Defects: defects}
	return application.OK
}

func (f *Factory) Verdict(id, actor string) application.Status {
	j := f.Jobs[id]
	if s := j.require("testing"); s != application.OK {
		return s
	}
	if !f.independent(j, actor) {
		return application.Forbidden
	}
	for _, sample := range f.Samples {
		if sample.Job == id && sample.Inspector == actor {
			return application.Forbidden
		}
	}
	q := &j.Quality
	if q.Tested*4 < j.Yield {
		return "sample"
	}
	q.Signer = actor
	if q.Defects*100 > q.Tested*2 {
		j.Status = "waste"
	} else {
		j.Status = "released"
		q.Good = j.Yield - q.Defects
	}
	return application.OK
}
