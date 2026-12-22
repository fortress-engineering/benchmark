package host

import (
	"strconv"
	"strings"

	"network/application"
	"network/depot"
	"network/wire"
)

type servicePeers struct{ call wire.Call }

func (p servicePeers) Entitlement(order string) (depot.Entitlement, application.Status) {
	r := p.call("merchant", wire.Command{Op: "entitlement", ID: order})
	if s := outcome(r); s != application.OK {
		return depot.Entitlement{}, s
	}
	fields := strings.Split(r.Rows[order], ":")
	if len(fields) != 5 {
		return depot.Entitlement{}, application.Disputed
	}
	remaining, err := strconv.Atoi(fields[2])
	if err != nil {
		return depot.Entitlement{}, application.Disputed
	}
	return depot.Entitlement{SKU: fields[0], Remaining: remaining}, application.OK
}

// Only service can create or dispatch these reservations. No other
// writer can cancel them, so terminal conflict confirms dispatch.
const repairPrefix = "R~"

func (p servicePeers) Reserve(part, site, sku string, units int) application.Status {
	s := outcome(p.call("warehouse", wire.Command{Op: "reserve", ID: repairPrefix + part, Site: site, SKU: sku, Units: units}))
	if s == application.Duplicate {
		return application.OK
	}
	return s
}

func (p servicePeers) Dispatch(part string) application.Status {
	s := outcome(p.call("warehouse", wire.Command{Op: "dispatch", ID: repairPrefix + part}))
	if s == application.Conflict {
		return application.OK
	}
	return s
}

func (p servicePeers) Book(ticket, device, site string) application.Status {
	return outcome(p.call("carrier", wire.Command{Op: "book", ID: repairPrefix + ticket, Ref: device, Site: site, Units: 1}))
}

func (p servicePeers) Track(ticket string) application.Status {
	return outcome(p.call("carrier", wire.Command{Op: "track", ID: repairPrefix + ticket}))
}
