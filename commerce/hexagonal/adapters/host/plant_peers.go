package host

import (
	"network/application"
	"network/wire"
)

type plantStock struct{ call wire.Call }

// The host protects M~ and plant never cancels a reservation. Only a
// previous success for this slip or job can produce the replay response.
func (p plantStock) deliver(request wire.Command, replay application.Status) application.Status {
	request.ID = "M~" + request.ID
	status := outcome(p.call("warehouse", request))
	if status == replay {
		return application.OK
	}
	return status
}

func (p plantStock) Reserve(slip, site, sku string, units int) application.Status {
	return p.deliver(wire.Command{Op: "reserve", ID: slip, Site: site, SKU: sku, Units: units}, application.Duplicate)
}

func (p plantStock) Dispatch(slip string) application.Status {
	return p.deliver(wire.Command{Op: "dispatch", ID: slip}, application.Conflict)
}

func (p plantStock) Receive(job, site, sku string, units int) application.Status {
	return p.deliver(wire.Command{Op: "receive", ID: job, Site: site, SKU: sku, Units: units}, application.Duplicate)
}
