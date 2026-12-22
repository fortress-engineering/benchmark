package fleet

import "network/wire"

type trip struct {
	Lane, Truck, Driver string
	Planned, Due        int
	Status              string
	Manifest            []string
	Weight              int
	Departed, Arrived   int
	Receiver            string
	Freight             int
}

func (f *fleet) journey(t *trip, c wire.Command) wire.Result {
	switch c.Op {
	case "withdraw":
		if t.Status != "planned" {
			return result("conflict")
		}
		if t.Weight > 0 {
			return result("busy")
		}
		t.Status = "cancelled"
	case "depart":
		return f.depart(t, c.Actor)
	case "arrive":
		return f.arrive(t, c.ID, c.Actor)
	case "trip":
		if c.Version == 1 {
			return row(c.ID, t.Lane, t.Truck, t.Driver, t.Planned, t.Due, t.Status)
		}
		return row(c.ID, t.Lane, t.Truck, t.Driver, t.Planned, t.Due, t.Status, t.Weight, t.Departed, t.Arrived, t.Receiver)
	case "finish":
		return f.finish(t)
	case "economics":
		if t.Status != "complete" {
			return result("conflict")
		}
		e := f.economics(t)
		return row(c.ID, e.Freight, e.Exposure, e.Filed, e.Recovered, e.net())
	}
	return result("ok")
}

func (f *fleet) depart(t *trip, actor string) wire.Result {
	if t.Status != "planned" {
		return result("conflict")
	}
	if actor != t.Driver {
		return result("forbidden")
	}
	if f.Today < t.Planned {
		return result("early")
	}
	if f.Lanes[t.Lane].Blocked {
		return result("blocked")
	}
	if f.Trucks[t.Truck].Grounded {
		return result("grounded")
	}
	for _, other := range f.Trips {
		if other.Status == "moving" && (other.Driver == t.Driver || other.Truck == t.Truck) {
			return result("busy")
		}
	}
	if t.Weight == 0 {
		return result("empty")
	}
	for _, id := range t.Manifest {
		if s := f.Cargo[id].Status; s != "cancelled" && s != "loaded" {
			return result("waiting")
		}
	}
	t.Status, t.Departed = "moving", f.Today
	return result("ok")
}

func (f *fleet) arrive(t *trip, id, actor string) wire.Result {
	if t.Status != "moving" {
		return result("conflict")
	}
	if actor == t.Driver {
		return result("forbidden")
	}
	if f.Today < t.Departed+f.Lanes[t.Lane].Days {
		return result("early")
	}
	for _, key := range t.Manifest {
		item := f.Cargo[key]
		if item.Status == "loaded" && item.Kind == "cold" {
			if f.climate(id).Days != f.Today-t.Departed+1 {
				return result("gap")
			}
			break
		}
	}
	t.Status, t.Arrived, t.Receiver = "arrived", f.Today, actor
	for _, key := range t.Manifest {
		if item := f.Cargo[key]; item.Status == "loaded" {
			item.Status = "awaiting"
		}
	}
	return result("ok")
}
