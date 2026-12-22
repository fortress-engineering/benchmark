package border

import (
	"strconv"
	"strings"

	"network/group/border/internal/customs"
	"network/group/border/internal/transit"
	"network/wire"
)

type gateway struct{ call wire.Call }

func peerError(code string) string {
	switch code {
	case "ok":
		return ""
	case "lost", "offline":
		return "deferred"
	case "":
		return "mismatch"
	default:
		return code
	}
}
func (g gateway) read(service, op, id string, length int) ([]string, string) {
	result := g.call(service, wire.Command{Op: op, ID: id})
	if err := peerError(result.Code); err != "" {
		return nil, err
	}
	fields := strings.Split(result.Rows[id], ":")
	if len(fields) != length {
		return nil, "mismatch"
	}
	return fields, ""
}

func (g gateway) Unit(id string) (customs.Unit, string) {
	f, err := g.read("charter", "unit", id, 4)
	if err != "" {
		return customs.Unit{}, err
	}
	return customs.Unit{Company: f[0], Status: f[3]}, ""
}

func (g gateway) Wire(id string) (customs.Wire, string) {
	f, err := g.read("treasury", "wire", id, 8)
	if err != "" {
		return customs.Wire{}, err
	}
	amount, e := strconv.Atoi(f[1])
	if e != nil {
		return customs.Wire{}, "mismatch"
	}
	return customs.Wire{Principal: amount, Maker: f[4], Status: f[7]}, ""
}

func (g gateway) Delivery(id string) (transit.Delivery, string) {
	f, err := g.read("customs", "delivery", id, 3)
	if err != "" {
		return transit.Delivery{}, err
	}
	units, e := strconv.Atoi(f[1])
	if e != nil {
		return transit.Delivery{}, "mismatch"
	}
	return transit.Delivery{Item: f[0], Units: units, Status: f[2]}, ""
}
func (g gateway) Item(id string) (transit.Item, string) {
	f, err := g.read("customs", "item", id, 10)
	if err != "" {
		return transit.Item{}, err
	}
	released, e := strconv.Atoi(f[8])
	if e != nil {
		return transit.Item{}, "mismatch"
	}
	return transit.Item{Declaration: f[0], SKU: f[1], Released: released}, ""
}
func (g gateway) Declaration(id string) (transit.Declaration, string) {
	f, err := g.read("customs", "declaration", id, 9)
	if err != "" {
		return transit.Declaration{}, err
	}
	return transit.Declaration{Importer: f[0], Site: f[1], Origin: f[2]}, ""
}

func (g gateway) SignClearance(id, mandate, unit, actor string, items int) string {
	return peerError(g.call("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: actor, Key: "customs", Kind: "inspect", Amount: items}).Code)
}
func (g gateway) SignShipment(id, mandate, unit, actor string, units int) string {
	return peerError(g.call("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: actor, Key: "transit", Kind: "ship", Amount: units}).Code)
}
func (g gateway) Receive(id, site, sku string, units int) string {
	return peerError(g.call("warehouse", wire.Command{Op: "receive", ID: "B~" + id, Site: site, SKU: sku, Units: units}).Code)
}
func (g gateway) Reserve(id, site, sku string, units int) string {
	return peerError(g.call("warehouse", wire.Command{Op: "reserve", ID: "T~" + id, Site: site, SKU: sku, Units: units}).Code)
}
func (g gateway) Cancel(id string) string {
	return peerError(g.call("warehouse", wire.Command{Op: "cancel", ID: "T~" + id}).Code)
}
func (g gateway) Dispatch(id string) string {
	return peerError(g.call("warehouse", wire.Command{Op: "dispatch", ID: "T~" + id}).Code)
}
