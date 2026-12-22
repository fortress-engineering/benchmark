package border

import (
	"strconv"
	"strings"

	"network/wire"
)

// peers adapts one host-supplied call to the business capabilities. No
// operations here infer completion from duplicate or terminal responses.
type peers struct{ call wire.Call }

func (p peers) request(service string, c wire.Command) (map[string]string, string) {
	r := p.call(service, c)
	switch r.Code {
	case "offline", "lost":
		return nil, "deferred"
	case "ok":
		return r.Rows, ""
	default:
		return nil, r.Code
	}
}

func (p peers) read(service, op, id string, count int) ([]string, string) {
	rows, failure := p.request(service, wire.Command{Op: op, ID: id})
	if failure != "" {
		return nil, failure
	}
	parts := strings.Split(rows[id], ":")
	if len(parts) != count {
		return nil, "mismatch"
	}
	return parts, ""
}

func (p peers) Unit(id string) (string, string, string) {
	f, failure := p.read("charter", "unit", id, 4)
	if failure != "" {
		return "", "", failure
	}
	return f[0], f[3], ""
}

func (p peers) Transfer(id string) (int, string, string, string) {
	f, failure := p.read("treasury", "wire", id, 8)
	if failure != "" {
		return 0, "", "", failure
	}
	principal, err := strconv.Atoi(f[1])
	if err != nil {
		return 0, "", "", "mismatch"
	}
	return principal, f[4], f[7], ""
}

func (p peers) Delivery(id string) (string, int, string, string) {
	f, failure := p.read("customs", "delivery", id, 3)
	if failure != "" {
		return "", 0, "", failure
	}
	units, err := strconv.Atoi(f[1])
	if err != nil {
		return "", 0, "", "mismatch"
	}
	return f[0], units, f[2], ""
}

func (p peers) Item(id string) (string, string, int, string) {
	f, failure := p.read("customs", "item", id, 10)
	if failure != "" {
		return "", "", 0, failure
	}
	released, err := strconv.Atoi(f[8])
	if err != nil {
		return "", "", 0, "mismatch"
	}
	return f[0], f[1], released, ""
}

func (p peers) Declaration(id string) (string, string, string, string) {
	f, failure := p.read("customs", "declaration", id, 9)
	if failure != "" {
		return "", "", "", failure
	}
	return f[0], f[1], f[2], ""
}

func (p peers) SignInspection(id, mandate, unit, actor string, items int) string {
	_, failure := p.request("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit,
		Actor: actor, Key: "customs", Kind: "inspect", Amount: items})
	return failure
}

func (p peers) SignShipment(id, mandate, unit, actor string, units int) string {
	_, failure := p.request("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit,
		Actor: actor, Key: "transit", Kind: "ship", Amount: units})
	return failure
}

func (p peers) Receive(id, site, sku string, units int) string {
	_, failure := p.request("warehouse", wire.Command{Op: "receive", ID: "B~" + id, Site: site, SKU: sku, Units: units})
	return failure
}

func (p peers) Reserve(id, site, sku string, units int) string {
	_, failure := p.request("warehouse", wire.Command{Op: "reserve", ID: "T~" + id, Site: site, SKU: sku, Units: units})
	return failure
}

func (p peers) Cancel(id string) string {
	_, failure := p.request("warehouse", wire.Command{Op: "cancel", ID: "T~" + id})
	return failure
}

func (p peers) Dispatch(id string) string {
	_, failure := p.request("warehouse", wire.Command{Op: "dispatch", ID: "T~" + id})
	return failure
}
