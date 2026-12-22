package energy

import (
	"strconv"

	"network/group/energy/internal/telemetry"
	"network/wire"
)

// Metering serves one device or settlement operation.
func Metering(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := restore("metering", previous, telemetry.New)
	rows, err := meterCommand(s, c, peers{call})
	return reply("metering", previous, s, rows, err)
}

func meterCommand(s *telemetry.Registry, c wire.Command, p peers) (map[string]string, string) {
	id := c.ID
	flow := telemetry.Flow{Import: int64(c.Amount), Export: int64(c.Tax)}
	switch c.Op {
	case "install":
		return nil, s.Install(p, id, c.Ref, c.Actor, flow.Import)
	case "isolate":
		return nil, s.Isolate(id)
	case "reconnect":
		return nil, s.Reconnect(id)
	case "upgrade":
		return nil, s.Upgrade(id, c.Actor)
	case "packet":
		return nil, s.Packet(id, c.Ref, c.Day, c.Version, flow)
	case "adjust":
		return nil, s.Adjust(id, c.Ref, c.Actor, flow)
	case "validate":
		return nil, s.Validate(id, c.Actor)
	case "window":
		return nil, s.Open(id, c.Ref, c.Day, c.Units)
	case "estimate":
		return nil, s.Estimate(id, c.Ref, c.Day, flow.Import, c.Actor)
	case "cancel":
		return nil, s.Cancel(id)
	case "propose":
		return nil, s.Propose(id, c.Actor)
	case "seal":
		return nil, s.Seal(id, c.Actor)
	case "instrument":
		m := s.Meters[id]
		if m == nil {
			return nil, "missing"
		}
		return one(id, m.Facility, m.Unit, m.Operator, m.Status, m.Limit, m.Generation, m.Through), ""
	case "reading":
		r := s.Readings[id]
		if r == nil {
			return nil, "missing"
		}
		f := s.Meters[r.Meter].Sample(id)
		if c.Version == 1 {
			return one(id, r.Meter, r.Slot, f.Net(), r.Status), ""
		}
		return one(id, r.Meter, r.Slot, f.Net(), r.Status, f.Import, f.Export), ""
	case "trace":
		history, err := s.Trace(id)
		if err != "" {
			return nil, err
		}
		rows := map[string]string{}
		for key, r := range history {
			rows[key] = fields(r.Previous, r.Status)
		}
		return rows, ""
	case "gaps":
		gaps, err := s.Gaps(id)
		if err != "" {
			return nil, err
		}
		rows := map[string]string{}
		for i, status := range gaps {
			rows[strconv.Itoa(i)] = status
		}
		return rows, ""
	case "period":
		w := s.Windows[id]
		if w == nil {
			return nil, "missing"
		}
		return one(id, w.Meter, w.First, w.Last, w.Status, w.Estimates, w.Peak), ""
	case "consumption":
		w, err := s.Closed(id)
		if err != "" {
			return nil, err
		}
		m := s.Meters[w.Meter]
		if c.Version == 1 {
			return one(id, m.Unit, m.Facility, w.First, w.Last, w.Totals.Net()), ""
		}
		return one(id, m.Unit, m.Facility, w.First, w.Last, w.Totals.Import, w.Totals.Export, w.Peak, w.Estimates), ""
	case "series":
		series, err := s.Series(id)
		if err != "" {
			return nil, err
		}
		rows := map[string]string{}
		for i, r := range series {
			rows[strconv.Itoa(i)] = fields(r.Import, r.Export, r.Status)
		}
		return rows, ""
	default:
		return nil, "unknown"
	}
}
