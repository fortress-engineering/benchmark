package main

import (
	"network/containment"
	"network/decision"
	"network/relief"
	"network/wire"
	"strconv"
	"strings"
)

type assuranceGateway struct{ gateway }

func (g assuranceGateway) fields(service, op, id string, count int) ([]string, decision.Code) {
	rows, d := g.contact(service, wire.Command{Op: op, ID: id})
	if d != decision.OK {
		return nil, d
	}
	f := strings.Split(rows[id], ":")
	if len(f) != count {
		return nil, decision.Disputed
	}
	return f, decision.OK
}

func (g assuranceGateway) Trace(lot string) (map[string]containment.Job, decision.Code) {
	rows, d := g.contact("plant", wire.Command{Op: "trace", ID: lot})
	if d != decision.OK {
		return nil, d
	}
	jobs := map[string]containment.Job{}
	for id, value := range rows {
		f := strings.Split(value, ":")
		if len(f) != 5 {
			return nil, decision.Disputed
		}
		consumed, e1 := strconv.Atoi(f[1])
		good, e2 := strconv.Atoi(f[3])
		stocked, e3 := strconv.Atoi(f[4])
		if e1 != nil || e2 != nil || e3 != nil {
			return nil, decision.Disputed
		}
		jobs[id] = containment.Job{SKU: f[0], Consumed: consumed, Status: f[2], Good: good, Stocked: stocked}
	}
	return jobs, decision.OK
}

func (g assuranceGateway) Bulletin(id string) (containment.Bulletin, decision.Code) {
	f, d := g.fields("service", "bulletin", id, 5)
	if d != decision.OK {
		return containment.Bulletin{}, d
	}
	end, err := strconv.Atoi(f[2])
	if err != nil {
		return containment.Bulletin{}, decision.Disputed
	}
	return containment.Bulletin{SKU: f[0], Site: f[1], End: end, Status: f[3]}, decision.OK
}

func (g assuranceGateway) Device(id string) (containment.Device, decision.Code) {
	f, d := g.fields("service", "device", id, 9)
	if d != decision.OK {
		return containment.Device{}, d
	}
	return containment.Device{Order: f[0], Owner: f[2], Status: f[5]}, decision.OK
}

func (g assuranceGateway) Repair(id string) (containment.Repair, decision.Code) {
	f, d := g.fields("service", "case", id, 10)
	if d != decision.OK {
		return containment.Repair{}, d
	}
	closed, err := strconv.Atoi(f[9])
	if err != nil {
		return containment.Repair{}, decision.Disputed
	}
	return containment.Repair{Device: f[0], Owner: f[1], Site: f[2], Bulletin: f[4], Status: f[6], Closed: closed}, decision.OK
}

func (g assuranceGateway) ExportedOffer(sale string) (string, decision.Code) {
	f, d := g.fields("sales", "progress", sale, 7)
	if d != decision.OK {
		return "", d
	}
	if f[2] != "exported" {
		return "", decision.Waiting
	}
	return f[0], decision.OK
}

func (g assuranceGateway) Product(offer string) (string, decision.Code) {
	f, d := g.fields("sales", "offer", offer, 15)
	if d != decision.OK {
		return "", d
	}
	return f[1], decision.OK
}

// Exclusive Q~ keys plus irreversible grading let a terminal reservation
// confirm the previous attempt even when the original reply was lost.
func (g assuranceGateway) Reserve(id, site, sku string, units int) decision.Code {
	_, d := g.contact("warehouse", wire.Command{Op: "reserve", ID: "Q~" + id, Site: site, SKU: sku, Units: units})
	if d == decision.Duplicate {
		return decision.OK
	}
	return d
}

func (g assuranceGateway) Dispose(id string, destroy bool) decision.Code {
	op := "cancel"
	if destroy {
		op = "dispatch"
	}
	_, d := g.contact("warehouse", wire.Command{Op: op, ID: "Q~" + id})
	if d == decision.Conflict {
		return decision.OK
	}
	return d
}

func (g assuranceGateway) Payout(id, approver string, amount int) decision.Code {
	_, d := g.contact("merchant", wire.Command{Op: "payout", ID: "Q~" + id, Actor: approver, Amount: amount})
	if d == decision.Duplicate {
		return decision.OK
	}
	return d
}

func (g assuranceGateway) Payment(id string) (relief.Payment, decision.Code) {
	f, d := g.fields("merchant", "payment", "Q~"+id, 9)
	if d != decision.OK {
		return relief.Payment{}, d
	}
	amount, e1 := strconv.Atoi(f[2])
	period, e2 := strconv.Atoi(f[7])
	if e1 != nil || e2 != nil {
		return relief.Payment{}, decision.Disputed
	}
	return relief.Payment{Kind: f[0], Amount: amount, Status: f[4], Originator: f[5], Period: period}, decision.OK
}
