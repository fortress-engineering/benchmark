package host

import (
	"strconv"
	"strings"

	"network/application"
	"network/rental"
	"network/wire"
)

type rentalPeers struct{ call wire.Call }

func (p rentalPeers) Account(buyer string) (rental.Account, application.Status) {
	result := p.call("sales", wire.Command{Op: "account", ID: buyer, Version: 2})
	if s := outcome(result); s != application.OK {
		return rental.Account{}, s
	}
	fields := strings.Split(result.Rows[buyer], ":")
	if len(fields) != 7 {
		return rental.Account{}, application.Disputed
	}
	past, err := strconv.Atoi(fields[5])
	if err != nil {
		return rental.Account{}, application.Disputed
	}
	return rental.Account{Active: fields[3] == "active", PastDue: past}, application.OK
}

// Exclusive keys and immutable requests let the peer confirm a lost acknowledgment.
func (p rentalPeers) acknowledge(service string, c wire.Command, replay application.Status) application.Status {
	s := outcome(p.call(service, c))
	if s == replay {
		return application.OK
	}
	return s
}

func (p rentalPeers) HoldAsset(serial, site, sku string) application.Status {
	return p.acknowledge("warehouse", wire.Command{Op: "reserve", ID: "L~" + serial, Site: site, SKU: sku, Units: 1}, application.Duplicate)
}

func (p rentalPeers) IssueAsset(serial string) application.Status {
	return p.acknowledge("warehouse", wire.Command{Op: "dispatch", ID: "L~" + serial}, application.Conflict)
}

func (p rentalPeers) HoldParts(job, site, sku string, units int) application.Status {
	return p.acknowledge("warehouse", wire.Command{Op: "reserve", ID: "L~P~" + job, Site: site, SKU: sku, Units: units}, application.Duplicate)
}

func (p rentalPeers) IssueParts(job string) application.Status {
	return p.acknowledge("warehouse", wire.Command{Op: "dispatch", ID: "L~P~" + job}, application.Conflict)
}

func (p rentalPeers) Fund(booking string, amount int) application.Status {
	return p.acknowledge("merchant", wire.Command{Op: "fund", ID: "L~" + booking, Amount: amount}, application.Duplicate)
}
