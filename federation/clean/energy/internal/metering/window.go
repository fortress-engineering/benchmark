package metering

import "network/group/energy/internal/telemetry"

func (s Service) Window(id, meter string, first, length int) string {
	if s.Store.Periods[id] != nil {
		return "duplicate"
	}
	m := s.Store.Meters[meter]
	if m == nil {
		return "missing"
	}
	if !telemetry.ValidRange(first, length) {
		return "invalid"
	}
	if first != m.Through+1 {
		return "gap"
	}
	if s.Store.Active(meter) != nil {
		return "pending"
	}
	s.Store.Periods[id] = &telemetry.Period{Meter: meter, First: first, Last: first + length - 1, Status: "open"}
	return ""
}

func (s Service) period(id, state string) (*telemetry.Period, string) {
	p := s.Store.Periods[id]
	if p == nil {
		return nil, "missing"
	}
	if p.Status != state {
		return nil, "conflict"
	}
	return p, ""
}

func (s Service) Gaps(id string) (map[int]string, string) {
	p, code := s.period(id, "open")
	if code != "" {
		return nil, code
	}
	return p.Gaps(s.Store.Series(p)), ""
}

func (s Service) Estimate(id, ref, actor string, slot, amount int) string {
	if s.Store.Readings[id] != nil {
		return "duplicate"
	}
	p, code := s.period(ref, "open")
	if code != "" {
		return code
	}
	if !p.Contains(slot) {
		return "outside"
	}
	series := s.Store.Series(p)
	if series[slot] != nil {
		return "duplicate"
	}
	m := s.Store.Meters[p.Meter]
	if m.Operator != actor {
		return "denied"
	}
	f := telemetry.Flow{Import: amount}
	if !m.Accepts(f) {
		return "invalid"
	}
	if !p.Allows(series.Sum().Estimates + 1) {
		return "quota"
	}
	r := &telemetry.Reading{Meter: p.Meter, Slot: slot, Status: "estimated"}
	r.Record(m.Generation, f)
	s.Store.Readings[id] = r
	return ""
}

func (s Service) Cancel(id string) string {
	p := s.Store.Periods[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "open" && p.Status != "proposed" {
		return "conflict"
	}
	p.Status = "cancelled"
	return ""
}

func (s Service) Propose(id, actor string) string {
	p, code := s.period(id, "open")
	if code != "" {
		return code
	}
	if actor != s.Store.Meters[p.Meter].Operator {
		return "denied"
	}
	series := s.Store.Series(p)
	if len(p.Gaps(series)) != 0 {
		return "incomplete"
	}
	totals := series.Sum()
	if !p.Allows(totals.Estimates) {
		return "quota"
	}
	p.Totals = totals
	p.Status = "proposed"
	return ""
}

func (s Service) Seal(id, actor string) string {
	p, code := s.period(id, "proposed")
	if code != "" {
		return code
	}
	m := s.Store.Meters[p.Meter]
	if actor == m.Operator {
		return "separation"
	}
	m.Through = p.Last
	p.Status = "closed"
	return ""
}

func (s Service) Closed(id string) (*telemetry.Period, string) {
	return s.period(id, "closed")
}
