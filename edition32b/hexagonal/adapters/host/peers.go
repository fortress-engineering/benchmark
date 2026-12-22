package host

import (
	"strconv"
	"strings"

	"network/application"
	"network/merchant"
	"network/wire"
)

type peers struct{ call wire.Call }

func outcome(result wire.Result) application.Status {
	switch result.Code {
	case "offline", "lost":
		return "deferred"
	default:
		return application.Status(result.Code)
	}
}

func (p peers) Dock(id string, goods merchant.Parcel) application.Status {
	return outcome(p.call("warehouse", wire.Command{Op: "dock", ID: id, Ref: goods.Order,
		Site: goods.Site, SKU: goods.SKU, Units: goods.Units}))
}

func (p peers) Lookup(id string) (merchant.Inspection, application.Status) {
	result := p.call("warehouse", wire.Command{Op: "receipt", ID: id})
	if status := outcome(result); status != application.OK {
		return merchant.Inspection{}, status
	}
	fields := strings.Split(result.Rows[id], ":")
	if len(fields) != 6 {
		return merchant.Inspection{}, application.Disputed
	}
	units, err := strconv.Atoi(fields[3])
	if err != nil {
		return merchant.Inspection{}, application.Disputed
	}
	return merchant.Inspection{
		Parcel:   merchant.Parcel{Order: fields[0], Site: fields[1], SKU: fields[2], Units: units},
		Decision: fields[4], Inspector: fields[5],
	}, application.OK
}

func (p peers) Book(id, ref, site string, units int) application.Status {
	return outcome(p.call("carrier", wire.Command{Op: "book", ID: id, Ref: ref, Site: site, Units: units}))
}

func (p peers) Track(id string) application.Status {
	return outcome(p.call("carrier", wire.Command{Op: "track", ID: id}))
}

func (p peers) Send(i merchant.Instruction) application.Status      { return p.bank("send", i) }
func (p peers) Reconcile(i merchant.Instruction) application.Status { return p.bank("reconcile", i) }

func (p peers) bank(op string, i merchant.Instruction) application.Status {
	status := outcome(p.call("bank", wire.Command{Op: op, ID: i.ID, Kind: i.Kind, Amount: i.Amount}))
	switch status {
	case "absent":
		return "unmatched"
	case "mismatch":
		return application.Disputed
	default:
		return status
	}
}
