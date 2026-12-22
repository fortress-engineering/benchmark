package host

import (
	"strconv"
	"strings"

	"network/application"
	"network/assurance"
	"network/wire"
)

type assurancePeers struct{ call wire.Call }

func (p assurancePeers) read(service, op, id string, width int) ([]string, application.Status) {
	r := p.call(service, wire.Command{Op: op, ID: id, Version: 2})
	if s := outcome(r); s != application.OK {
		return nil, s
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != width {
		return nil, application.Disputed
	}
	return fields, application.OK
}

func (p assurancePeers) Trace(lot string) (map[string]assurance.Production, application.Status) {
	r := p.call("plant", wire.Command{Op: "trace", ID: lot, Version: 2})
	if s := outcome(r); s != application.OK {
		return nil, s
	}
	jobs := make(map[string]assurance.Production)
	for job, line := range r.Rows {
		f := strings.Split(line, ":")
		if len(f) != 5 {
			return nil, application.Disputed
		}
		consumed, e1 := strconv.Atoi(f[1])
		good, e2 := strconv.Atoi(f[3])
		stocked, e3 := strconv.Atoi(f[4])
		if e1 != nil || e2 != nil || e3 != nil {
			return nil, application.Disputed
		}
		jobs[job] = assurance.Production{SKU: f[0], Consumed: consumed, Status: f[2], Good: good, Stocked: stocked}
	}
	return jobs, application.OK
}

func (p assurancePeers) Bulletin(key string) (assurance.Bulletin, application.Status) {
	f, s := p.read("service", "bulletin", key, 5)
	if s != application.OK {
		return assurance.Bulletin{}, s
	}
	end, err := strconv.Atoi(f[2])
	if err != nil {
		return assurance.Bulletin{}, application.Disputed
	}
	return assurance.Bulletin{SKU: f[0], Site: f[1], End: end, Active: f[3] == "active"}, application.OK
}

func (p assurancePeers) Device(serial string) (assurance.Device, application.Status) {
	f, s := p.read("service", "device", serial, 9)
	if s != application.OK {
		return assurance.Device{}, s
	}
	d := assurance.Device{Owner: f[2], Active: f[5] == "active"}
	if sale, ok := strings.CutPrefix(f[0], "S~"); ok {
		d.Sale = sale
	}
	return d, application.OK
}

func (p assurancePeers) Repair(ticket string) (assurance.Repair, application.Status) {
	f, s := p.read("service", "case", ticket, 10)
	if s != application.OK {
		return assurance.Repair{}, s
	}
	day, err := strconv.Atoi(f[9])
	if err != nil {
		return assurance.Repair{}, application.Disputed
	}
	return assurance.Repair{Device: f[0], Owner: f[1], Site: f[2], Bulletin: f[4], Closed: f[6] == "closed", CloseDay: day}, application.OK
}

func (p assurancePeers) Progress(sale string) (assurance.Sale, application.Status) {
	f, s := p.read("sales", "progress", sale, 7)
	if s != application.OK {
		return assurance.Sale{}, s
	}
	return assurance.Sale{Offer: f[0], Exported: f[2] == "exported"}, application.OK
}

func (p assurancePeers) OfferSKU(offer string) (string, application.Status) {
	f, s := p.read("sales", "offer", offer, 15)
	if s != application.OK {
		return "", s
	}
	return f[1], application.OK
}

// The host reserves Q~ and the application seals each decision before
// contacting a peer. Replay responses therefore confirm this same effect.
func (p assurancePeers) deliver(service string, c wire.Command, replay application.Status) application.Status {
	c.ID = "Q~" + c.ID
	s := outcome(p.call(service, c))
	if s == replay {
		return application.OK
	}
	return s
}

func (p assurancePeers) Reserve(hold, site, sku string, units int) application.Status {
	return p.deliver("warehouse", wire.Command{Op: "reserve", ID: hold, Site: site, SKU: sku, Units: units}, application.Duplicate)
}

func (p assurancePeers) Cancel(hold string) application.Status {
	return p.deliver("warehouse", wire.Command{Op: "cancel", ID: hold}, application.Conflict)
}

func (p assurancePeers) Dispatch(hold string) application.Status {
	return p.deliver("warehouse", wire.Command{Op: "dispatch", ID: hold}, application.Conflict)
}

func (p assurancePeers) Payout(grant, approver string, amount int) application.Status {
	return p.deliver("merchant", wire.Command{Op: "payout", ID: grant, Amount: amount, Actor: approver}, application.Duplicate)
}

func (p assurancePeers) Payment(grant string) (assurance.Payment, application.Status) {
	f, s := p.read("merchant", "payment", "Q~"+grant, 9)
	if s != application.OK {
		return assurance.Payment{}, s
	}
	amount, e1 := strconv.Atoi(f[2])
	period, e2 := strconv.Atoi(f[7])
	if e1 != nil || e2 != nil {
		return assurance.Payment{}, application.Disputed
	}
	return assurance.Payment{Kind: f[0], Amount: amount, Settled: f[4] == "settled", Originator: f[5], Period: period}, application.OK
}
