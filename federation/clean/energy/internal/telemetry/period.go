package telemetry

type Totals struct {
	Flow
	Peak, Estimates int
}

type Period struct {
	Meter, Status string
	First, Last   int
	Totals
}

func ValidRange(first, length int) bool {
	last := first + length - 1
	return first >= 1 && length >= 1 && length <= 96 && last <= 1000000 && (first-1)/96 == (last-1)/96
}

func (p Period) Contains(slot int) bool    { return p.First <= slot && slot <= p.Last }
func (p Period) Allows(estimates int) bool { return estimates*4 <= p.Last-p.First+1 }

type Intervals map[int]*Reading

func (s Registry) Series(p *Period) Intervals {
	readings := Intervals{}
	for _, r := range s.Readings {
		if r.Meter == p.Meter && p.Contains(r.Slot) && r.Status != "replaced" {
			readings[r.Slot] = r
		}
	}
	return readings
}

func (p Period) Gaps(readings Intervals) map[int]string {
	gaps := map[int]string{}
	for slot := p.First; slot <= p.Last; slot++ {
		if r := readings[slot]; r == nil {
			gaps[slot] = "missing"
		} else if r.Status == "suspect" {
			gaps[slot] = "suspect"
		}
	}
	return gaps
}

func (readings Intervals) Sum() Totals {
	var t Totals
	for _, r := range readings {
		f := r.Energy()
		t.Import += f.Import
		t.Export += f.Export
		t.Peak = max(t.Peak, f.Net())
		if r.Status == "estimated" {
			t.Estimates++
		}
	}
	return t
}
