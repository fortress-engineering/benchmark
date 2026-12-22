package border

import (
	"encoding/json"

	"network/wire"
)

type transitOffice struct {
	Today     int
	Batches   map[string]*batch
	Rights    map[string]*right
	Carriers  map[string]*carrier
	Shipments map[string]*shipment
}

type right struct {
	Destination, SKU, Status  string
	Expiry, Quota, Held, Sent int
}

type carrier struct {
	Dispatcher, Status string
	Capacity           int
}

// Transit handles one command on distribution rights and shipment custody.
func Transit(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var s transitOffice
	if previous == nil {
		s = transitOffice{
			Today: 1, Batches: make(map[string]*batch), Rights: make(map[string]*right),
			Carriers: make(map[string]*carrier), Shipments: make(map[string]*shipment),
		}
	} else if json.Unmarshal(previous, &s) != nil || s.Today < 1 || s.Today > 365000 ||
		s.Batches == nil || s.Rights == nil || s.Carriers == nil || s.Shipments == nil {
		panic("invalid transit snapshot")
	}
	return finish(previous, &s, s.execute(c, call))
}

func (s *transitOffice) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today {
			return result("stale")
		}
		if c.Day > 365000 {
			return result("invalid")
		}
		s.Today = c.Day
	case "register", "validate", "admit", "void", "batch":
		return s.intake(c, call)
	case "license":
		if s.Rights[c.ID] != nil {
			return result("duplicate")
		}
		if c.Day < s.Today || c.Day > 365000 || c.Units < 1 || c.Units > 1000000 {
			return result("invalid")
		}
		s.Rights[c.ID] = &right{Destination: c.Kind, SKU: c.SKU, Expiry: c.Day, Quota: c.Units, Status: "active"}
	case "revoke":
		r := s.Rights[c.ID]
		if r == nil {
			return result("missing")
		}
		if r.Status != "active" {
			return result("conflict")
		}
		r.Status = "revoked"
	case "authority":
		r := s.Rights[c.ID]
		if r == nil {
			return result("missing")
		}
		return row(c.ID, "%s:%s:%d:%d:%s:%d:%d", r.Destination, r.SKU, r.Expiry, r.Quota, r.Status, r.Held, r.Sent)
	case "carrier":
		if s.Carriers[c.ID] != nil {
			return result("duplicate")
		}
		if c.Amount < 1 || c.Amount > 1000000 {
			return result("invalid")
		}
		s.Carriers[c.ID] = &carrier{Dispatcher: c.Actor, Capacity: c.Amount, Status: "ready"}
	case "ground", "restore":
		v := s.Carriers[c.ID]
		if v == nil {
			return result("missing")
		}
		if c.Op == "ground" {
			if v.Status != "ready" {
				return result("conflict")
			}
			v.Status = "grounded"
		} else {
			if v.Status != "grounded" {
				return result("conflict")
			}
			v.Status = "ready"
		}
	case "book":
		return s.book(c)
	case "assign", "unassign", "approve", "reserve", "cancel", "recall", "release", "depart", "dispatch", "shipment":
		return s.transport(c, call)
	case "receive", "survey", "recover", "settle", "loss", "arrivals":
		return s.proof(c)
	default:
		return result("unknown")
	}
	return result("ok")
}
