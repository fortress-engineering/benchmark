package main

import (
	"network/decision"
	"network/depots"
	"network/freight"
	"network/haulage"
	"network/wire"
)

func init() { wire.Register("fleet", fleet) }

type transport struct {
	Today   int
	Network depots.Network
	Board   haulage.Board
	Books   freight.Books
}

func fleet(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	f := transport{1, depots.New(), haulage.New(), freight.New()}
	restore(previous, &f)
	if r, ok := f.read(c); ok {
		return previous, r
	}
	d := f.execute(c, fleetStock{gateway{call}})
	return commit(previous, &f, answer(d))
}

func (f *transport) execute(c wire.Command, stock haulage.Stock) decision.Code {
	id, ref, actor, today := c.ID, c.Ref, c.Actor, f.Today
	n, b := f.Network, f.Board
	j := b.Trips[id]
	trip, cargo := b.Lookup(id)
	switch c.Op {
	case "advance":
		if c.Day <= today || c.Day > 365000 {
			return "stale"
		}
		f.Today = c.Day
		return decision.OK
	case "terminal":
		return n.Open(id, c.Kind, c.Units)
	case "lane":
		return n.Connect(id, depots.Lane{From: c.Site, To: ref, Days: c.Day, Toll: c.Amount, KM: c.Tax})
	case "embargo", "reopen":
		return n.Lanes[id].Embargo(c.Op == "embargo")
	case "vehicle":
		return b.Register(id, c.Kind, c.Units, c.Amount)
	case "ground", "restore":
		return b.Vehicles[id].Ground(c.Op == "ground")
	case "license":
		return b.License(id, c.Kind, c.Day, c.Units, today)
	case "run":
		leg, blocked := f.leg(ref)
		return b.Plan(id, haulage.Assignment{Lane: ref, Truck: c.Key, Driver: actor, Planned: c.Day}, leg, blocked, today)
	case "withdraw":
		return j.Withdraw()
	case "freight":
		return b.Book(id, ref, haulage.Consignment{SKU: c.SKU, Kind: c.Kind, Units: c.Units, KgPerPiece: c.Amount, Price: c.Tax, Promised: c.Day})
	case "cancel":
		return cargo.Cancel()
	case "commit":
		return cargo.Commit()
	case "reserve":
		return trip.Reserve(id, cargo, stock)
	case "load":
		return cargo.Load(id, stock)
	case "depart":
		return b.Depart(id, actor, today, j != nil && n.Lanes[j.Lane].Blocked)
	case "reading":
		return b.Observe(id, ref, haulage.Sample{Day: c.Day, Tenths: c.Amount}, today)
	case "arrive":
		return j.Arrive(actor, today)
	case "unload":
		if trip == nil {
			return decision.Missing
		}
		return trip.Unload(cargo, actor, c.Units, today, n.Terminals[trip.Destination])
	case "test":
		return trip.Test(cargo, actor, c.Kind)
	case "receive":
		return trip.Receive(id, cargo, stock)
	case "finish":
		if d := j.Finish(); d != decision.OK {
			return d
		}
		f.Books.Post(f.completion(id, j))
		return decision.OK
	case "claim":
		_, known := b.CargoTrip[ref]
		return f.Books.File(id, ref, actor, c.Amount, today, known)
	case "settle":
		return f.Books.Settle(id, actor, c.Amount)
	case "seal":
		return f.Books.Seal(id, ref, today, n.Terminals[ref] != nil)
	}
	return decision.Unknown
}

func (f transport) leg(id string) (*haulage.Leg, bool) {
	n := f.Network
	l := n.Lanes[id]
	if l == nil {
		return nil, false
	}
	from, to := n.Terminals[l.From], n.Terminals[l.To]
	return &haulage.Leg{Origin: l.From, Destination: l.To, Days: l.Days, KM: l.KM, Toll: l.Toll, UnloadLimit: to.Capacity, Cold: from.Kind == "cold" && to.Kind == "cold"}, l.Blocked
}

// Transfer immutable discharge facts to the freight ledger in the
// same local transaction as journey completion.
func (f transport) completion(id string, j *haulage.Journey) freight.Completion {
	run := freight.Completion{Trip: id, Destination: j.Destination, Driver: j.Driver, Receiver: j.Receiver, Toll: j.Toll, KM: j.KM, Rate: f.Board.Vehicles[j.Truck].Rate, Deliveries: map[string]freight.Delivery{}}
	for key, c := range j.Manifest {
		if c.Status == "cancelled" {
			continue
		}
		run.Deliveries[key] = freight.Delivery{Weight: c.Weight(), Units: c.Units, Accepted: c.Accepted, Promised: c.Promised, Discharge: c.Discharge, Price: c.Price}
	}
	return run
}
