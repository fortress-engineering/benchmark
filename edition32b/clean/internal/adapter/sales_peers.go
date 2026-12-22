package adapter

import (
	"network/internal/domain"
	"network/wire"
)

type distribution struct{ gateway }

const salesPrefix = "S~"

func (d distribution) Reserve(id, site, sku string, units int) domain.Fault {
	_, f := d.request("warehouse", wire.Command{Op: "reserve", ID: salesPrefix + id, Site: site, SKU: sku, Units: units})
	return f
}
func (d distribution) Cancel(id string) domain.Fault {
	_, f := d.request("warehouse", wire.Command{Op: "cancel", ID: salesPrefix + id})
	return f
}
func (d distribution) Dispatch(id string) domain.Fault {
	_, f := d.request("warehouse", wire.Command{Op: "dispatch", ID: salesPrefix + id})
	return f
}
func (d distribution) Book(id, ref, site string, units int) domain.Fault {
	return d.gateway.Book(salesPrefix+id, ref, site, units)
}
func (d distribution) Track(id string) domain.Fault {
	return d.gateway.Track(salesPrefix + id)
}
func (d distribution) ImportOrder(id, sku string, units, gross, tax int) domain.Fault {
	_, f := d.request("merchant", wire.Command{Op: "order", ID: salesPrefix + id, SKU: sku, Units: units, Amount: gross, Tax: tax})
	return f
}
