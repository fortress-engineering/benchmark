package metering

type window struct {
	First, Last int
	Status      string
	Frozen      totals
}

type totals struct {
	Energy          flow
	Peak, Estimates int
}

func (w *window) contains(slot int) bool {
	return slot >= w.First && slot <= w.Last
}

func (w *window) active() bool { return w.Status == "open" || w.Status == "proposed" }

func (w *window) allowance() int { return (w.Last - w.First + 1) / 4 }

func (m *meter) pending() *window {
	for _, w := range m.Windows {
		if w.active() {
			return w
		}
	}
	return nil
}

func (m *meter) open(id string, first, duration int) string {
	last := first + duration - 1
	if first < 1 || duration < 1 || duration > 96 || last > 1_000_000 || (first-1)/96 != (last-1)/96 {
		return "invalid"
	}
	if first != m.Through+1 {
		return "gap"
	}
	if m.pending() != nil {
		return "pending"
	}
	m.Windows[id] = &window{First: first, Last: last, Status: "open"}
	return "ok"
}

// Compute against live tips each time. An estimate inherited from a
// cancelled window counts only if its slot is still covered and uncorrected.
func (m *meter) survey(w *window) (totals, map[int]string) {
	var t totals
	gaps := make(map[int]string)
	for slot := w.First; slot <= w.Last; slot++ {
		r := m.current(slot)
		if r == nil {
			gaps[slot] = "missing"
			continue
		}
		if r.Status == "suspect" {
			gaps[slot] = "suspect"
			continue
		}
		if r.Status == "estimated" {
			t.Estimates++
		}
		f := r.energy()
		t.Energy.Import += f.Import
		t.Energy.Export += f.Export
		t.Peak = max(t.Peak, f.net())
	}
	return t, gaps
}

func (m *meter) estimate(w *window, id, actor string, slot, amount int) string {
	if w.Status != "open" {
		return "conflict"
	}
	if !w.contains(slot) {
		return "outside"
	}
	if m.current(slot) != nil {
		return "duplicate"
	}
	if actor != m.Operator {
		return "denied"
	}
	if amount < 0 || amount > m.Limit {
		return "invalid"
	}
	t, _ := m.survey(w)
	if t.Estimates >= w.allowance() {
		return "quota"
	}
	return m.record(id, slot, flow{Import: amount}, true)
}

func (w *window) cancel() string {
	if !w.active() {
		return "conflict"
	}
	w.Status = "cancelled"
	return "ok"
}

func (m *meter) propose(w *window, actor string) string {
	if w.Status != "open" {
		return "conflict"
	}
	if actor != m.Operator {
		return "denied"
	}
	t, gaps := m.survey(w)
	if len(gaps) != 0 {
		return "incomplete"
	}
	if t.Estimates > w.allowance() {
		return "quota"
	}
	w.Frozen = t
	w.Status = "proposed"
	return "ok"
}

func (m *meter) seal(w *window, actor string) string {
	if w.Status != "proposed" {
		return "conflict"
	}
	if actor == m.Operator {
		return "separation"
	}
	m.Through = w.Last
	w.Status = "closed"
	return "ok"
}
