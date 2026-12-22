package host

import (
	"network/application"
	"network/wire"
)

// Every outbound effect uses the wire host's exclusive sales namespace.
const salesPrefix = "S~"

type salesPeers struct{ call wire.Call }

func (p salesPeers) Reserve(sale, site, sku string, units int) application.Status {
	return outcome(p.call("warehouse", wire.Command{Op: "reserve", ID: salesPrefix + sale, Site: site, SKU: sku, Units: units}))
}

func (p salesPeers) Cancel(sale string) application.Status {
	return outcome(p.call("warehouse", wire.Command{Op: "cancel", ID: salesPrefix + sale}))
}

func (p salesPeers) Dispatch(sale string) application.Status {
	return outcome(p.call("warehouse", wire.Command{Op: "dispatch", ID: salesPrefix + sale}))
}

func (p salesPeers) Book(sale, buyer, site string, units int) application.Status {
	return outcome(p.call("carrier", wire.Command{Op: "book", ID: salesPrefix + sale, Ref: buyer, Site: site, Units: units}))
}

func (p salesPeers) Track(sale string) application.Status {
	return outcome(p.call("carrier", wire.Command{Op: "track", ID: salesPrefix + sale}))
}

func (p salesPeers) Import(sale, sku string, units, gross, tax int) application.Status {
	return outcome(p.call("merchant", wire.Command{Op: "order", ID: salesPrefix + sale, SKU: sku, Units: units, Amount: gross, Tax: tax}))
}
