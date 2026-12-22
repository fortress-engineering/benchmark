package transit

import (
	"network/wire"
	"strconv"
	"strings"
)

// Local evidence is translated from public projections. No customs storage
// types or policies are visible to the custody register.
type receipt struct {
	item      string
	units     int
	delivered bool
}
type classification struct {
	declaration, sku string
	released         int
}
type provenance struct{ importer, site, origin string }

type deliverySource interface {
	delivery(id string) (receipt, string)
	item(id string) (classification, string)
	declaration(id string) (provenance, string)
}
type signatory interface {
	sign(id, mandate, unit, actor string, units int) string
}
type warehouse interface {
	reserve(id, site, sku string, units int) string
	cancel(id string) string
	dispatch(id string) string
}

type peers struct{ call wire.Call }

func (p peers) request(to string, c wire.Command) (string, string) {
	r := p.call(to, c)
	switch r.Code {
	case "offline", "lost":
		return "", "deferred"
	case "ok":
		return r.Rows[c.ID], ""
	default:
		return "", r.Code
	}
}

func (p peers) projection(op, id string, width int) ([]string, string) {
	row, err := p.request("customs", wire.Command{Op: op, ID: id})
	if err != "" {
		return nil, err
	}
	fields := strings.Split(row, ":")
	if len(fields) != width {
		return nil, "mismatch"
	}
	return fields, ""
}

func (p peers) delivery(id string) (receipt, string) {
	f, err := p.projection("delivery", id, 3)
	if err != "" {
		return receipt{}, err
	}
	units, e := strconv.Atoi(f[1])
	if e != nil {
		return receipt{}, "mismatch"
	}
	return receipt{f[0], units, f[2] == "delivered"}, ""
}

func (p peers) item(id string) (classification, string) {
	f, err := p.projection("item", id, 10)
	if err != "" {
		return classification{}, err
	}
	released, e := strconv.Atoi(f[8])
	if e != nil {
		return classification{}, "mismatch"
	}
	return classification{f[0], f[1], released}, ""
}

func (p peers) declaration(id string) (provenance, string) {
	f, err := p.projection("declaration", id, 9)
	if err != "" {
		return provenance{}, err
	}
	return provenance{f[0], f[1], f[2]}, ""
}

func (p peers) sign(id, mandate, unit, actor string, units int) string {
	_, err := p.request("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: actor, Key: "transit", Kind: "ship", Amount: units})
	return err
}

func (p peers) reserve(id, site, sku string, units int) string {
	_, err := p.request("warehouse", wire.Command{Op: "reserve", ID: "T~" + id, Site: site, SKU: sku, Units: units})
	if err == "duplicate" {
		return ""
	}
	return err
}

// Cancelling and dispatching are mutually exclusive durable intents. A
// terminal reservation can only be the result of this same requested action.
func (p peers) complete(op, id string) string {
	_, err := p.request("warehouse", wire.Command{Op: op, ID: "T~" + id})
	if err == "conflict" {
		return ""
	}
	return err
}
func (p peers) cancel(id string) string   { return p.complete("cancel", id) }
func (p peers) dispatch(id string) string { return p.complete("dispatch", id) }
