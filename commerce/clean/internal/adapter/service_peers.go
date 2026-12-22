package adapter

import (
	"network/internal/domain"
	"network/wire"
	"strconv"
	"strings"
)

type depotPeers struct{ gateway }

const repairPrefix = "R~"

func (p depotPeers) Entitlement(order string) (string, int, domain.Fault) {
	rows, f := p.request("merchant", wire.Command{Op: "entitlement", ID: order})
	if f != "" {
		return "", 0, f
	}
	fields := strings.Split(rows[order], ":")
	if len(fields) != 5 {
		return "", 0, domain.Disputed
	}
	remaining, err := strconv.Atoi(fields[2])
	if err != nil {
		return "", 0, domain.Disputed
	}
	return fields[0], remaining, ""
}

func (p depotPeers) Reserve(id, site, sku string, units int) domain.Fault {
	_, f := p.request("warehouse", wire.Command{Op: "reserve", ID: repairPrefix + id, Site: site, SKU: sku, Units: units})
	return f
}

func (p depotPeers) Dispatch(id string) domain.Fault {
	_, f := p.request("warehouse", wire.Command{Op: "dispatch", ID: repairPrefix + id})
	return f
}

func (p depotPeers) Book(id, ref, site string, units int) domain.Fault {
	return p.gateway.Book(repairPrefix+id, ref, site, units)
}

func (p depotPeers) Track(id string) domain.Fault {
	return p.gateway.Track(repairPrefix + id)
}
