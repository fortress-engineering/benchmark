package adapter

import (
	"network/internal/domain"
	"network/wire"
	"strconv"
	"strings"
)

type assurancePeers struct{ gateway }

const assurancePrefix = "Q~"

func (p assurancePeers) Trace(lot string) (map[string]domain.Exposure, domain.Fault) {
	rows, f := p.request("plant", wire.Command{Op: "trace", ID: lot})
	if f != "" {
		return nil, f
	}
	jobs := make(map[string]domain.Exposure)
	for id, line := range rows {
		v := strings.Split(line, ":")
		if len(v) != 5 {
			return nil, domain.Disputed
		}
		consumed, e1 := strconv.Atoi(v[1])
		good, e2 := strconv.Atoi(v[3])
		stocked, e3 := strconv.Atoi(v[4])
		if e1 != nil || e2 != nil || e3 != nil {
			return nil, domain.Disputed
		}
		jobs[id] = domain.Exposure{SKU: v[0], Consumed: consumed, Status: v[2], Good: good, Stocked: stocked}
	}
	return jobs, ""
}

func (p assurancePeers) projection(service, op, id string, size int) ([]string, domain.Fault) {
	rows, f := p.request(service, wire.Command{Op: op, ID: id})
	if f != "" {
		return nil, f
	}
	v := strings.Split(rows[id], ":")
	if len(v) != size {
		return nil, domain.Disputed
	}
	return v, ""
}

func (p assurancePeers) Bulletin(id string) (string, string, string, int, domain.Fault) {
	v, f := p.projection("service", "bulletin", id, 5)
	if f != "" {
		return "", "", "", 0, f
	}
	end, err := strconv.Atoi(v[2])
	if err != nil {
		return "", "", "", 0, domain.Disputed
	}
	return v[0], v[1], v[3], end, ""
}

func (p assurancePeers) Device(id string) (string, string, string, domain.Fault) {
	v, f := p.projection("service", "device", id, 9)
	if f != "" {
		return "", "", "", f
	}
	return v[0], v[2], v[5], ""
}

func (p assurancePeers) Progress(id string) (string, string, domain.Fault) {
	v, f := p.projection("sales", "progress", id, 7)
	if f != "" {
		return "", "", f
	}
	return v[0], v[2], ""
}

func (p assurancePeers) OfferSKU(id string) (string, domain.Fault) {
	v, f := p.projection("sales", "offer", id, 15)
	if f != "" {
		return "", f
	}
	return v[1], ""
}

func (p assurancePeers) Repair(id string) (domain.RepairEvidence, domain.Fault) {
	v, f := p.projection("service", "case", id, 10)
	if f != "" {
		return domain.RepairEvidence{}, f
	}
	closed, err := strconv.Atoi(v[9])
	if err != nil {
		return domain.RepairEvidence{}, domain.Disputed
	}
	return domain.RepairEvidence{Device: v[0], Owner: v[1], Site: v[2], Bulletin: v[4], Status: v[6], Closed: closed}, ""
}

func (p assurancePeers) Reserve(id, site, sku string, units int) domain.Fault {
	_, f := p.request("warehouse", wire.Command{Op: "reserve", ID: assurancePrefix + id, Site: site, SKU: sku, Units: units})
	return f
}

func (p assurancePeers) Dispatch(id string) domain.Fault {
	_, f := p.request("warehouse", wire.Command{Op: "dispatch", ID: assurancePrefix + id})
	return f
}

func (p assurancePeers) Cancel(id string) domain.Fault {
	_, f := p.request("warehouse", wire.Command{Op: "cancel", ID: assurancePrefix + id})
	return f
}

func (p assurancePeers) Payout(id, actor string, amount int) domain.Fault {
	_, f := p.request("merchant", wire.Command{Op: "payout", ID: assurancePrefix + id, Actor: actor, Amount: amount})
	return f
}

func (p assurancePeers) Payment(id string) (string, string, string, int, int, domain.Fault) {
	v, f := p.projection("merchant", "payment", assurancePrefix+id, 9)
	if f != "" {
		return "", "", "", 0, 0, f
	}
	amount, e1 := strconv.Atoi(v[2])
	posted, e2 := strconv.Atoi(v[7])
	if e1 != nil || e2 != nil {
		return "", "", "", 0, 0, domain.Disputed
	}
	return v[0], v[4], v[5], amount, posted, ""
}
