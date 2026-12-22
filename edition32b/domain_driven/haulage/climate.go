package haulage

import "network/decision"

type Sample struct{ Day, Tenths int }
type Climate struct {
	Readings, DaysSampled, Excursions, Min, Max int
}

func (b Board) Observe(id, trip string, s Sample, today int) decision.Code {
	if _, exists := b.ReadingTrip[id]; exists {
		return decision.Duplicate
	}
	j := b.Trips[trip]
	if j == nil {
		return decision.Missing
	}
	if j.Status != "moving" {
		return decision.Conflict
	}
	if s.Day < j.Departed || s.Day > today || s.Tenths < -500 || s.Tenths > 800 {
		return decision.Invalid
	}
	j.Log[id] = s
	b.ReadingTrip[id] = trip
	return decision.OK
}

func (j *Journey) requiresMonitoring() bool {
	for _, c := range j.Manifest {
		if c.Status != "cancelled" && c.Kind == "cold" {
			return true
		}
	}
	return false
}

// The log admits samples only within the actual travel interval, so
// counting distinct days suffices even for backfilled observations.
func (j *Journey) Climate() Climate {
	var summary Climate
	sampled := map[int]bool{}
	for _, s := range j.Log {
		sampled[s.Day] = true
		if summary.Readings == 0 || s.Tenths < summary.Min {
			summary.Min = s.Tenths
		}
		if summary.Readings == 0 || s.Tenths > summary.Max {
			summary.Max = s.Tenths
		}
		if s.Tenths < 20 || s.Tenths > 80 {
			summary.Excursions++
		}
		summary.Readings++
	}
	summary.DaysSampled = len(sampled)
	return summary
}
