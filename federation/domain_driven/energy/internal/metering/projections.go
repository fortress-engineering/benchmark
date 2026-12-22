package metering

import (
	"fmt"
	"strconv"

	"network/wire"
)

func (reg registry) read(c wire.Command) wire.Result {
	rows := make(map[string]string)
	missing := wire.Result{Code: "missing"}
	switch c.Op {
	case "instrument":
		m := reg.meters[c.ID]
		if m == nil {
			return missing
		}
		rows[c.ID] = fmt.Sprintf("%s:%s:%s:%s:%d:%d:%d", m.Facility, m.Unit, m.Operator, m.Status, m.Limit, m.Generation, m.Through)
	case "reading", "trace":
		obs, ok := reg.readings[c.ID]
		if !ok {
			return missing
		}
		if c.Op == "trace" {
			previous := "-"
			for _, r := range reg.meters[obs.meterID].History[obs.slot] {
				rows[r.ID] = previous + ":" + r.Status
				previous = r.ID
			}
		} else {
			f := obs.reading.energy()
			rows[c.ID] = fmt.Sprintf("%s:%d:%d:%s", obs.meterID, obs.slot, f.net(), obs.reading.Status)
			if c.Version != 1 {
				rows[c.ID] += fmt.Sprintf(":%d:%d", f.Import, f.Export)
			}
		}
	default:
		s, ok := reg.windows[c.ID]
		if !ok {
			return missing
		}
		w, m := s.window, reg.meters[s.meterID]
		t := w.Frozen
		switch c.Op {
		case "period":
			rows[c.ID] = fmt.Sprintf("%s:%d:%d:%s:%d:%d", s.meterID, w.First, w.Last, w.Status, t.Estimates, t.Peak)
		case "gaps":
			if w.Status != "open" {
				return wire.Result{Code: "conflict"}
			}
			_, gaps := m.survey(w)
			for slot, reason := range gaps {
				rows[strconv.Itoa(slot)] = reason
			}
		case "consumption":
			if w.Status != "closed" {
				return wire.Result{Code: "conflict"}
			}
			rows[c.ID] = fmt.Sprintf("%s:%s:%d:%d:", m.Unit, m.Facility, w.First, w.Last)
			if c.Version == 1 {
				rows[c.ID] += strconv.Itoa(t.Energy.net())
			} else {
				rows[c.ID] += fmt.Sprintf("%d:%d:%d:%d", t.Energy.Import, t.Energy.Export, t.Peak, t.Estimates)
			}
		case "series":
			if w.Status != "closed" {
				return wire.Result{Code: "conflict"}
			}
			for slot := w.First; slot <= w.Last; slot++ {
				r := m.current(slot)
				f := r.energy()
				rows[strconv.Itoa(slot)] = fmt.Sprintf("%d:%d:%s", f.Import, f.Export, r.Status)
			}
		}
	}
	return wire.Result{Code: "ok", Rows: rows}
}
