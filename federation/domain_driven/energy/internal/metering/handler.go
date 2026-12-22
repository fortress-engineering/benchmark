// Package metering owns utility instruments, interval histories and periods.
package metering

import (
	"strings"

	"network/group/energy/internal/archive"
	"network/wire"
)

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	meters := make(map[string]*meter)
	archive.Load("metering", previous, &meters)
	reg := index(meters)
	switch c.Op {
	case "instrument", "reading", "trace", "gaps", "period", "consumption", "series":
		return previous, reg.read(c)
	}
	reply := wire.Result{Code: reg.change(c, outage(call))}
	if reply.Code != "ok" {
		return previous, reply
	}
	return archive.Save("metering", meters), reply
}

func outage(call wire.Call) facilityLookup {
	return func(facility string) (string, string) {
		reply := call("outage", wire.Command{Op: "facility", ID: facility})
		switch reply.Code {
		case "offline", "lost":
			return "", "deferred"
		case "ok":
			row := strings.Split(reply.Rows[facility], ":")
			if len(row) != 7 || row[1] == "" {
				return "", "invalid"
			}
			if row[5] != "operating" {
				return "", "conflict"
			}
			return row[1], "ok"
		default:
			return "", reply.Code
		}
	}
}

func (reg registry) change(c wire.Command, lookup facilityLookup) string {
	switch c.Op {
	case "install":
		return reg.install(c.ID, c.Ref, c.Actor, c.Amount, lookup)
	case "isolate", "reconnect", "upgrade":
		m := reg.meters[c.ID]
		if m == nil {
			return "missing"
		}
		switch c.Op {
		case "isolate":
			return m.isolate()
		case "reconnect":
			return m.reconnect()
		default:
			return m.upgrade(c.Actor)
		}
	case "packet", "adjust", "estimate":
		if _, used := reg.readings[c.ID]; used {
			return "duplicate"
		}
		switch c.Op {
		case "packet":
			m := reg.meters[c.Ref]
			if m == nil {
				return "missing"
			}
			return m.packet(c.ID, c.Day, c.Version, flow{c.Amount, c.Tax})
		case "adjust":
			prior, ok := reg.readings[c.Ref]
			if !ok {
				return "missing"
			}
			return reg.meters[prior.meterID].adjust(c.ID, c.Actor, prior.slot, prior.reading, flow{c.Amount, c.Tax})
		default:
			s, ok := reg.windows[c.Ref]
			if !ok {
				return "missing"
			}
			return reg.meters[s.meterID].estimate(s.window, c.ID, c.Actor, c.Day, c.Amount)
		}
	case "validate":
		obs, ok := reg.readings[c.ID]
		if !ok {
			return "missing"
		}
		return reg.meters[obs.meterID].validate(obs.reading, c.Actor)
	case "window":
		if _, used := reg.windows[c.ID]; used {
			return "duplicate"
		}
		m := reg.meters[c.Ref]
		if m == nil {
			return "missing"
		}
		return m.open(c.ID, c.Day, c.Units)
	case "cancel", "propose", "seal":
		s, ok := reg.windows[c.ID]
		if !ok {
			return "missing"
		}
		switch c.Op {
		case "cancel":
			return s.window.cancel()
		case "propose":
			return reg.meters[s.meterID].propose(s.window, c.Actor)
		default:
			return reg.meters[s.meterID].seal(s.window, c.Actor)
		}
	default:
		return "unknown"
	}
}
