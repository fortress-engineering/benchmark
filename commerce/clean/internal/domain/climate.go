package domain

type Reading struct {
	Trip             string
	Day, Temperature int
}

type Climate struct {
	Samples, Excursions, Min, Max int
	Days                          map[int]bool
}

func (j *Journey) Record(r Reading, today int) Fault {
	if j.Status != "moving" {
		return Conflict
	}
	if r.Day < j.Departed || r.Day > today || r.Temperature < -500 || r.Temperature > 800 {
		return Invalid
	}
	c := &j.Climate
	if c.Samples == 0 {
		c.Days = make(map[int]bool)
		c.Min, c.Max = r.Temperature, r.Temperature
	}
	c.Samples++
	c.Days[r.Day] = true
	c.Min = min(c.Min, r.Temperature)
	c.Max = max(c.Max, r.Temperature)
	if r.Temperature < 20 || r.Temperature > 80 {
		c.Excursions++
	}
	return ""
}

// Readings can only be added inside the actual travel interval.
func (c Climate) Covers(start, end int) bool { return len(c.Days) == end-start+1 }
