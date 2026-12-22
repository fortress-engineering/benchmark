package fleet

import "network/wire"

type cargo struct {
	Trip, SKU, Kind, Status        string
	Units, Weight, Price, Promised int
	Damaged, Accepted, Discharge   int
	Checker, Decision, Tester      string
	Freight                        int
	Claim                          string
}

func (f *fleet) book(c wire.Command) wire.Result {
	if f.Cargo[c.ID] != nil {
		return result("duplicate")
	}
	t := f.Trips[c.Ref]
	if t == nil {
		return result("missing")
	}
	if t.Status != "planned" {
		return result("conflict")
	}
	if !validKind(c.Kind) {
		return result("invalid")
	}
	l, v := f.Lanes[t.Lane], f.Trucks[t.Truck]
	dest := f.Terminals[l.To]
	if c.Kind == "cold" && (f.Terminals[l.From].Kind != "cold" || dest.Kind != "cold" || v.Kind != "cold") {
		return result("temperature")
	}
	if c.Units < 1 || c.Units > 10000 || c.Amount < 1 || c.Amount > 1000 || c.Tax < 1 || c.Tax > 100000 || c.Day < t.Due || c.Day > lastDay {
		return result("invalid")
	}
	weight := c.Units * c.Amount
	if c.Units > dest.Capacity || t.Weight+weight > v.Payload {
		return result("capacity")
	}
	f.Cargo[c.ID] = &cargo{Trip: c.Ref, SKU: c.SKU, Kind: c.Kind, Status: "booked", Units: c.Units, Weight: weight, Price: c.Tax, Promised: c.Day}
	t.Weight += weight
	t.Manifest = append(t.Manifest, c.ID)
	return result("ok")
}

func (f *fleet) custody(item *cargo, c wire.Command, call wire.Call) wire.Result {
	t := f.Trips[item.Trip]
	l := f.Lanes[t.Lane]
	switch c.Op {
	case "cancel":
		if item.Status != "booked" {
			return result("conflict")
		}
		item.Status = "cancelled"
		t.Weight -= item.Weight
	case "commit":
		if item.Status != "booked" && item.Status != "committed" {
			return result("conflict")
		}
		item.Status = "committed"
	case "reserve":
		return item.transfer(call, wire.Command{Op: "reserve", ID: "W~" + c.ID, Site: l.From, SKU: item.SKU, Units: item.Units}, "committed", "held", "duplicate")
	case "load":
		return item.transfer(call, wire.Command{Op: "dispatch", ID: "W~" + c.ID}, "held", "loaded", "conflict")
	case "unload":
		return f.unload(item, t, c)
	case "test":
		return item.test(t, c)
	case "receive":
		return item.transfer(call, wire.Command{Op: "receive", ID: "W~" + c.ID, Site: l.To, SKU: item.SKU, Units: item.Accepted}, "inspected", "stocked", "duplicate")
	case "cargo":
		return row(c.ID, item.Trip, item.SKU, item.Units, item.Weight, item.Status, item.Damaged, item.Accepted, item.Discharge, item.Checker, item.Decision)
	case "cost":
		if t.Status != "complete" || item.Status == "cancelled" {
			return result("conflict")
		}
		loss := item.loss()
		return row(c.ID, item.Freight, loss.value, loss.days, loss.penalty, loss.exposure())
	}
	return result("ok")
}

// Only fleet can mutate W~ entries. After a lost reply, the warehouse
// duplicate or terminal reservation proves the original write succeeded.
func (item *cargo) transfer(call wire.Call, request wire.Command, from, to, replay string) wire.Result {
	if item.Status == to {
		return result("ok")
	}
	if item.Status != from {
		return result("conflict")
	}
	r := call("warehouse", request)
	switch r.Code {
	case "offline", "lost":
		return result("deferred")
	case "ok", replay:
		item.Status = to
		return result("ok")
	default:
		return r
	}
}
