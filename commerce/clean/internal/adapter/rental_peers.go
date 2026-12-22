package adapter

import (
	"strconv"
	"strings"

	"network/internal/domain"
	"network/wire"
)

type rentalPeers struct{ gateway }

const rentalPrefix = "L~"

func (p rentalPeers) Reserve(id, site, sku string, units int) domain.Fault {
	_, f := p.request("warehouse", wire.Command{Op: "reserve", ID: rentalPrefix + id, Site: site, SKU: sku, Units: units})
	return f
}

func (p rentalPeers) Dispatch(id string) domain.Fault {
	_, f := p.request("warehouse", wire.Command{Op: "dispatch", ID: rentalPrefix + id})
	return f
}

func (p rentalPeers) Fund(id string, amount int) domain.Fault {
	_, f := p.request("merchant", wire.Command{Op: "fund", ID: rentalPrefix + id, Amount: amount})
	return f
}

func (p rentalPeers) Account(buyer string) (string, int, domain.Fault) {
	rows, f := p.request("sales", wire.Command{Op: "account", ID: buyer})
	if f != "" {
		return "", 0, f
	}
	fields := strings.Split(rows[buyer], ":")
	if len(fields) != 7 {
		return "", 0, domain.Disputed
	}
	due, err := strconv.Atoi(fields[5])
	if err != nil {
		return "", 0, domain.Disputed
	}
	return fields[3], due, ""
}
