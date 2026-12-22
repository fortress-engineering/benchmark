package adapter

import (
	"strconv"
	"strings"

	"network/internal/domain"
	"network/wire"
)

type gateway struct{ call wire.Call }

func (g gateway) request(service string, c wire.Command) (map[string]string, domain.Fault) {
	result := g.call(service, c)
	switch result.Code {
	case "ok":
		return result.Rows, ""
	case "offline", "lost":
		return nil, "deferred"
	default:
		return nil, domain.Fault(result.Code)
	}
}

func (g gateway) Dock(id string, i domain.Intake) domain.Fault {
	_, f := g.request("warehouse", wire.Command{Op: "dock", ID: id, Ref: i.Order, Site: i.Site, SKU: i.SKU, Units: i.Units})
	return f
}
func (g gateway) Receipt(id string) (domain.Receipt, domain.Fault) {
	rows, f := g.request("warehouse", wire.Command{Op: "receipt", ID: id})
	if f != "" {
		return domain.Receipt{}, f
	}
	parts := strings.Split(rows[id], ":")
	if len(parts) != 6 {
		return domain.Receipt{}, domain.Disputed
	}
	units, err := strconv.Atoi(parts[3])
	if err != nil {
		return domain.Receipt{}, domain.Disputed
	}
	return domain.Receipt{
		Intake: domain.Intake{Order: parts[0], Site: parts[1], SKU: parts[2], Units: units},
		Status: parts[4], Inspector: parts[5],
	}, ""
}
func (g gateway) Clear(id, kind string, amount int, reconcile bool) domain.Fault {
	op := "send"
	if reconcile {
		op = "reconcile"
	}
	_, f := g.request("bank", wire.Command{Op: op, ID: id, Kind: kind, Amount: amount})
	return f
}
func (g gateway) Book(id, ref, site string, units int) domain.Fault {
	_, f := g.request("carrier", wire.Command{Op: "book", ID: id, Ref: ref, Site: site, Units: units})
	return f
}
func (g gateway) Track(id string) domain.Fault {
	_, f := g.request("carrier", wire.Command{Op: "track", ID: id})
	return f
}
