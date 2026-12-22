package adapter

import (
	"strconv"
	"strings"

	"network/internal/application"
	"network/internal/domain"
	"network/wire"
)

func Count(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	o := application.NewCountingOffice()
	return executeKeyed(previous, c, o, func(cmd application.KeyedCommand) application.Result {
		return o.Handle(cmd, countStock{gateway{call}})
	}, presentCount)
}

type countStock struct{ gateway }

func (p countStock) Baseline(site, sku string) (int, int, string, domain.Fault) {
	rows, f := p.request("warehouse", wire.Command{Op: "stock", Site: site, SKU: sku})
	if f != "" {
		return 0, 0, "", f
	}
	fields := strings.Split(rows[sku], ":")
	if len(fields) != 6 {
		return 0, 0, "", domain.Disputed
	}
	before, err := strconv.Atoi(fields[0])
	reserved, err2 := strconv.Atoi(fields[1])
	if err != nil || err2 != nil {
		return 0, 0, "", domain.Disputed
	}
	return before, reserved, fields[5], ""
}

func (p countStock) Adjust(id string, a domain.StockAdjustment) domain.Fault {
	_, f := p.request("warehouse", wire.Command{
		Op: "adjust", ID: id, Site: a.Site, SKU: a.SKU, Units: a.After, Amount: a.Before, Tax: a.Reserved, Actor: a.Actor,
	})
	return f
}
