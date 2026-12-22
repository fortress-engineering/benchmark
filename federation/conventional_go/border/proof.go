package border

import (
	"fmt"

	"network/wire"
)

func (v *shipment) missing() int {
	if v.Arrived == 0 {
		return 0
	}
	return v.Units - v.Received
}

func (s *transitOffice) proof(c wire.Command) wire.Result {
	if c.Op == "arrivals" {
		if s.Carriers[c.ID] == nil {
			return result("missing")
		}
		rows := make(map[string]string)
		for id, v := range s.Shipments {
			if v.Carrier == c.ID && v.Arrived != 0 {
				rows[id] = fmt.Sprintf("%d:%d:%d:%d", v.Arrived, v.Arrived-v.Day, v.Received, v.missing())
			}
		}
		return wire.Result{Code: "ok", Rows: rows}
	}
	v := s.Shipments[c.ID]
	if v == nil {
		return result("missing")
	}
	switch c.Op {
	case "receive":
		if v.Status != "enroute" {
			return result("conflict")
		}
		if c.Actor == v.Sender || c.Actor == s.Carriers[v.Carrier].Dispatcher {
			return result("separation")
		}
		if c.Units < 0 || c.Units > v.Units {
			return result("invalid")
		}
		v.Receiver, v.Received, v.Arrived = c.Actor, c.Units, s.Today
		if v.Received == v.Units {
			v.Status = "delivered"
		} else {
			v.Status = "short"
		}
	case "survey":
		if v.Status != "short" {
			return result("conflict")
		}
		if c.Actor == v.Receiver || c.Actor == s.Carriers[v.Carrier].Dispatcher {
			return result("separation")
		}
		if c.Amount < 1 || c.Amount > 1000000 {
			return result("invalid")
		}
		v.Price, v.Status = c.Amount, "surveyed"
	case "recover":
		if v.Status != "surveyed" {
			return result("conflict")
		}
		if c.Units < 1 || c.Units > v.missing() {
			return result("invalid")
		}
		v.Received += c.Units
		if v.missing() == 0 {
			v.Status = "delivered"
		}
	case "settle":
		if v.Status != "surveyed" {
			return result("conflict")
		}
		if c.Amount < 0 || c.Amount > v.missing()*v.Price {
			return result("invalid")
		}
		v.Settlement, v.Status = c.Amount, "settled"
	case "loss":
		return row(c.ID, "%s:%d:%d:%d:%d", identifier(v.Receiver), v.missing(), v.Price, v.missing()*v.Price, v.Settlement)
	}
	return result("ok")
}
