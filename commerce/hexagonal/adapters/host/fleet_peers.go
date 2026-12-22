package host

import (
	"network/application"
	"network/wire"
)

type fleetWarehouse struct{ call wire.Call }

// W~ is reserved by the host. Commit rules exclude cancellation, so
// dispatch conflict for our own held cargo proves a previous dispatch.
func (w fleetWarehouse) apply(c wire.Command, replay application.Status) application.Status {
	c.ID = "W~" + c.ID
	s := outcome(w.call("warehouse", c))
	if s == replay {
		return application.OK
	}
	return s
}

func (w fleetWarehouse) Reserve(cargo, site, sku string, units int) application.Status {
	return w.apply(wire.Command{Op: "reserve", ID: cargo, Site: site, SKU: sku, Units: units}, application.Duplicate)
}

func (w fleetWarehouse) Dispatch(cargo string) application.Status {
	return w.apply(wire.Command{Op: "dispatch", ID: cargo}, application.Conflict)
}

func (w fleetWarehouse) Receive(cargo, site, sku string, units int) application.Status {
	return w.apply(wire.Command{Op: "receive", ID: cargo, Site: site, SKU: sku, Units: units}, application.Duplicate)
}
