package energy

import (
	"fmt"
	"strconv"

	"network/wire"
)

type window struct {
	Meter, Status string
	First, Last   int
	Totals        flows
	Peak          int64
	Estimates     int
}

func (w *window) contains(slot int) bool { return slot >= w.First && slot <= w.Last }
func (w *window) active() bool           { return w.Status == "open" || w.Status == "proposed" }
func (w *window) quota() int             { return (w.Last - w.First + 1) / 4 }

func (s *registry) active(meterID string) *window {
	for _, w := range s.Windows {
		if w.Meter == meterID && w.active() {
			return w
		}
	}
	return nil
}

// Rebuild the slot view from the current, unreplaced readings. Closed
// periods are immutable because both packets and adjustments check Through.
func (s *registry) slots(w *window) map[int]*reading {
	current := make(map[int]*reading)
	for _, r := range s.Readings {
		if r.Meter == w.Meter && w.contains(r.Slot) && r.Status != "replaced" {
			current[r.Slot] = r
		}
	}
	return current
}

func (s *registry) open(c wire.Command) wire.Result {
	if s.Windows[c.ID] != nil {
		return result("duplicate")
	}
	m := s.Meters[c.Ref]
	if m == nil {
		return result("missing")
	}
	last := c.Day + c.Units - 1
	if c.Day < 1 || c.Units < 1 || c.Units > 96 || last > 1_000_000 || (c.Day-1)/96 != (last-1)/96 {
		return result("invalid")
	}
	if c.Day != m.Through+1 {
		return result("gap")
	}
	if s.active(c.Ref) != nil {
		return result("pending")
	}
	s.Windows[c.ID] = &window{Meter: c.Ref, First: c.Day, Last: last, Status: "open"}
	return result("ok")
}

func (s *registry) estimate(c wire.Command) wire.Result {
	if s.Readings[c.ID] != nil {
		return result("duplicate")
	}
	w := s.Windows[c.Ref]
	if w == nil {
		return result("missing")
	}
	if w.Status != "open" {
		return result("conflict")
	}
	if !w.contains(c.Day) {
		return result("outside")
	}
	slots := s.slots(w)
	if slots[c.Day] != nil {
		return result("duplicate")
	}
	m := s.Meters[w.Meter]
	if c.Actor != m.Operator {
		return result("denied")
	}
	if c.Amount < 0 || int64(c.Amount) > m.Limit {
		return result("invalid")
	}
	estimates := 0
	for _, r := range slots {
		if r.Status == "estimated" {
			estimates++
		}
	}
	if estimates >= w.quota() {
		return result("quota")
	}
	r := &reading{Meter: w.Meter, Slot: c.Day, Status: "estimated"}
	r.store(m.Generation, flows{Import: int64(c.Amount)})
	s.Readings[c.ID] = r
	return result("ok")
}

func (w *window) gaps(slots map[int]*reading) wire.Result {
	out := map[string]string{}
	for i := w.First; i <= w.Last; i++ {
		if slots[i] == nil {
			out[strconv.Itoa(i)] = "missing"
		} else if slots[i].Status == "suspect" {
			out[strconv.Itoa(i)] = "suspect"
		}
	}
	return rows(out)
}

func (w *window) propose(slots map[int]*reading) wire.Result {
	var totals flows
	var peak int64
	estimates := 0
	for i := w.First; i <= w.Last; i++ {
		r := slots[i]
		if r == nil || (r.Status != "valid" && r.Status != "estimated") {
			return result("incomplete")
		}
		if r.Status == "estimated" {
			estimates++
		}
		f := r.energy()
		totals.Import += f.Import
		totals.Export += f.Export
		peak = max(peak, f.Import-f.Export)
	}
	if estimates > w.quota() {
		return result("quota")
	}
	w.Status = "proposed"
	w.Totals, w.Peak, w.Estimates = totals, peak, estimates
	return result("ok")
}

func (s *registry) period(c wire.Command) wire.Result {
	w := s.Windows[c.ID]
	if w == nil {
		return result("missing")
	}
	m := s.Meters[w.Meter]
	switch c.Op {
	case "gaps":
		if w.Status != "open" {
			return result("conflict")
		}
		return w.gaps(s.slots(w))
	case "cancel":
		if !w.active() {
			return result("conflict")
		}
		w.Status = "cancelled"
	case "propose":
		if w.Status != "open" {
			return result("conflict")
		}
		if c.Actor != m.Operator {
			return result("denied")
		}
		return w.propose(s.slots(w))
	case "seal":
		if w.Status != "proposed" {
			return result("conflict")
		}
		if c.Actor == m.Operator {
			return result("separation")
		}
		w.Status = "closed"
		m.Through = w.Last
	case "period":
		return row(c.ID, "%s:%d:%d:%s:%d:%d", w.Meter, w.First, w.Last, w.Status, w.Estimates, w.Peak)
	case "consumption":
		if w.Status != "closed" {
			return result("conflict")
		}
		f := w.Totals
		if c.Version == 1 {
			return row(c.ID, "%s:%s:%d:%d:%d", m.Unit, m.Facility, w.First, w.Last, f.Import-f.Export)
		}
		return row(c.ID, "%s:%s:%d:%d:%d:%d:%d:%d", m.Unit, m.Facility, w.First, w.Last, f.Import, f.Export, w.Peak, w.Estimates)
	case "series":
		if w.Status != "closed" {
			return result("conflict")
		}
		out := map[string]string{}
		for i, r := range s.slots(w) {
			f := r.energy()
			out[strconv.Itoa(i)] = fmt.Sprintf("%d:%d:%s", f.Import, f.Export, r.Status)
		}
		return rows(out)
	}
	return result("ok")
}
