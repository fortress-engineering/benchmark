package telemetry

type Window struct {
	Meter, Status string
	First, Last   int
	Totals        Flow
	Estimates     int
	Peak          int64
}

func (w *Window) contains(slot int) bool       { return slot >= w.First && slot <= w.Last }
func (w *Window) overQuota(estimates int) bool { return estimates*4 > w.Last-w.First+1 }

func (s *Registry) Open(id, meter string, first, duration int) string {
	if s.Windows[id] != nil {
		return "duplicate"
	}
	m := s.Meters[meter]
	if m == nil {
		return "missing"
	}
	last := first + duration - 1
	if first < 1 || duration < 1 || duration > 96 || last > 1000000 || (first-1)/96 != (last-1)/96 {
		return "invalid"
	}
	if first != m.Through+1 {
		return "gap"
	}
	if m.Pending != "" {
		return "pending"
	}
	s.Windows[id] = &Window{Meter: meter, First: first, Last: last, Status: "open"}
	m.Pending = id
	return ""
}

func (s *Registry) window(id, status string) (*Window, string) {
	w := s.Windows[id]
	if w == nil {
		return nil, "missing"
	}
	if w.Status != status {
		return nil, "conflict"
	}
	return w, ""
}

func (s *Registry) Gaps(id string) (map[int]string, string) {
	w, err := s.window(id, "open")
	if err != "" {
		return nil, err
	}
	gaps := map[int]string{}
	m := s.Meters[w.Meter]
	for i := w.First; i <= w.Last; i++ {
		if r := s.Readings[m.Current[i]]; r == nil {
			gaps[i] = "missing"
		} else if r.Status == "suspect" {
			gaps[i] = "suspect"
		}
	}
	return gaps, ""
}

func (s *Registry) Estimate(id, period string, slot int, amount int64, actor string) string {
	if s.Readings[id] != nil {
		return "duplicate"
	}
	w, err := s.window(period, "open")
	if err != "" {
		return err
	}
	if !w.contains(slot) {
		return "outside"
	}
	m := s.Meters[w.Meter]
	if m.Current[slot] != "" {
		return "duplicate"
	}
	if actor != m.Operator {
		return "denied"
	}
	if amount < 0 || amount > m.Limit {
		return "invalid"
	}
	estimates := 1
	for i := w.First; i <= w.Last; i++ {
		if r := s.Readings[m.Current[i]]; r != nil && r.Status == "estimated" {
			estimates++
		}
	}
	if w.overQuota(estimates) {
		return "quota"
	}
	s.record(id, w.Meter, slot, Flow{Import: amount}, true)
	return ""
}

func (s *Registry) Cancel(id string) string {
	w := s.Windows[id]
	if w == nil {
		return "missing"
	}
	if w.Status != "open" && w.Status != "proposed" {
		return "conflict"
	}
	w.Status = "cancelled"
	s.Meters[w.Meter].Pending = ""
	return ""
}

func (s *Registry) Propose(id, actor string) string {
	w, err := s.window(id, "open")
	if err != "" {
		return err
	}
	m := s.Meters[w.Meter]
	if actor != m.Operator {
		return "denied"
	}
	var totals Flow
	var peak int64
	estimates := 0
	for i := w.First; i <= w.Last; i++ {
		key := m.Current[i]
		r := s.Readings[key]
		if r == nil || r.Status == "suspect" {
			return "incomplete"
		}
		if r.Status == "estimated" {
			estimates++
		}
		f := m.Sample(key)
		totals.Import += f.Import
		totals.Export += f.Export
		peak = max(peak, f.Net())
	}
	if w.overQuota(estimates) {
		return "quota"
	}
	w.Totals, w.Estimates, w.Peak = totals, estimates, peak
	w.Status = "proposed"
	return ""
}

func (s *Registry) Seal(id, actor string) string {
	w, err := s.window(id, "proposed")
	if err != "" {
		return err
	}
	m := s.Meters[w.Meter]
	if actor == m.Operator {
		return "separation"
	}
	w.Status = "closed"
	m.Through = w.Last
	m.Pending = ""
	return ""
}

func (s *Registry) Closed(id string) (*Window, string) { return s.window(id, "closed") }

type Interval struct {
	Flow
	Status string
}

// Closed slots are immutable, so a series can use the meter's current index
// even after subsequent settlements and storage upgrades.
func (s *Registry) Series(id string) (map[int]Interval, string) {
	w, err := s.Closed(id)
	if err != "" {
		return nil, err
	}
	series := map[int]Interval{}
	m := s.Meters[w.Meter]
	for slot := w.First; slot <= w.Last; slot++ {
		key := m.Current[slot]
		series[slot] = Interval{m.Sample(key), s.Readings[key].Status}
	}
	return series, ""
}
