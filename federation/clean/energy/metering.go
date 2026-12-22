package energy

import (
	"fmt"
	"network/group/energy/internal/metering"
	"network/group/energy/internal/telemetry"
	"network/wire"
	"strconv"
)

var _ wire.Handler = Metering

func Metering(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := telemetry.NewRegistry()
	restore("metering", previous, &store)
	s := metering.Service{Store: store, Directory: peers{call}}
	return commit("metering", previous, store, meterCommand(s, c))
}

func meterCommand(s metering.Service, c wire.Command) wire.Result {
	switch c.Op {
	case "install":
		return mutation(s.Install(c.ID, c.Ref, c.Actor, c.Amount))
	case "isolate", "reconnect":
		return mutation(s.SetOnline(c.ID, c.Op == "reconnect"))
	case "upgrade":
		return mutation(s.Upgrade(c.ID, c.Actor))
	case "packet":
		return mutation(s.Packet(c.ID, c.Ref, c.Day, c.Version, telemetry.Flow{Import: c.Amount, Export: c.Tax}))
	case "adjust":
		return mutation(s.Adjust(c.ID, c.Ref, c.Actor, telemetry.Flow{Import: c.Amount, Export: c.Tax}))
	case "validate":
		return mutation(s.Validate(c.ID, c.Actor))
	case "window":
		return mutation(s.Window(c.ID, c.Ref, c.Day, c.Units))
	case "estimate":
		return mutation(s.Estimate(c.ID, c.Ref, c.Actor, c.Day, c.Amount))
	case "cancel":
		return mutation(s.Cancel(c.ID))
	case "propose":
		return mutation(s.Propose(c.ID, c.Actor))
	case "seal":
		return mutation(s.Seal(c.ID, c.Actor))
	default:
		return meterRead(s, c)
	}
}

func meterRead(s metering.Service, c wire.Command) wire.Result {
	rows := map[string]string{}
	switch c.Op {
	case "instrument":
		m := s.Store.Meters[c.ID]
		if m == nil {
			return reply("missing", nil)
		}
		return row(c.ID, "%s:%s:%s:%s:%d:%d:%d", m.Facility, m.Unit, m.Operator, m.Status, m.Limit, m.Generation, m.Through)
	case "reading":
		r := s.Store.Readings[c.ID]
		if r == nil {
			return reply("missing", nil)
		}
		f := r.Energy()
		if c.Version == 1 {
			return row(c.ID, "%s:%d:%d:%s", r.Meter, r.Slot, f.Net(), r.Status)
		}
		return row(c.ID, "%s:%d:%d:%s:%d:%d", r.Meter, r.Slot, f.Net(), r.Status, f.Import, f.Export)
	case "trace":
		readings, code := s.Trace(c.ID)
		for id, r := range readings {
			rows[id] = identifier(r.Previous) + ":" + r.Status
		}
		return reply(code, rows)
	case "period":
		p := s.Store.Periods[c.ID]
		if p == nil {
			return reply("missing", nil)
		}
		return row(c.ID, "%s:%d:%d:%s:%d:%d", p.Meter, p.First, p.Last, p.Status, p.Estimates, p.Peak)
	case "gaps":
		gaps, code := s.Gaps(c.ID)
		for slot, status := range gaps {
			rows[strconv.Itoa(slot)] = status
		}
		return reply(code, rows)
	case "consumption", "series":
		p, code := s.Closed(c.ID)
		if code != "" {
			return reply(code, nil)
		}
		if c.Op == "series" {
			for slot, r := range s.Store.Series(p) {
				f := r.Energy()
				rows[strconv.Itoa(slot)] = fmt.Sprintf("%d:%d:%s", f.Import, f.Export, r.Status)
			}
			return reply("", rows)
		}
		m := s.Store.Meters[p.Meter]
		if c.Version == 1 {
			return row(c.ID, "%s:%s:%d:%d:%d", m.Unit, m.Facility, p.First, p.Last, p.Net())
		}
		return row(c.ID, "%s:%s:%d:%d:%d:%d:%d:%d", m.Unit, m.Facility, p.First, p.Last, p.Import, p.Export, p.Peak, p.Estimates)
	default:
		return reply("unknown", nil)
	}
}
