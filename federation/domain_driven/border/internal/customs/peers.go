package customs

import (
	"network/wire"
	"strconv"
	"strings"
)

// Only these facts cross into the customs model.
type unitRecord struct {
	company string
	active  bool
}
type remittance struct {
	principal int
	maker     string
	final     bool
}
type unitDirectory interface {
	lookup(unit string) (unitRecord, string)
}
type clearingHouse interface {
	transfer(key string) (remittance, string)
}
type authorizer interface {
	sign(id, mandate, unit, actor string, items int) string
}
type receivingDock interface {
	receive(id, site, sku string, units int) string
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

func (p peers) lookup(unit string) (unitRecord, string) {
	row, err := p.request("charter", wire.Command{Op: "unit", ID: unit})
	if err != "" {
		return unitRecord{}, err
	}
	fields := strings.Split(row, ":")
	if len(fields) != 4 {
		return unitRecord{}, "mismatch"
	}
	return unitRecord{fields[0], fields[3] == "active"}, ""
}

func (p peers) transfer(key string) (remittance, string) {
	row, err := p.request("treasury", wire.Command{Op: "wire", ID: key})
	if err != "" {
		return remittance{}, err
	}
	fields := strings.Split(row, ":")
	if len(fields) != 8 {
		return remittance{}, "mismatch"
	}
	principal, e := strconv.Atoi(fields[1])
	if e != nil {
		return remittance{}, "mismatch"
	}
	return remittance{principal, fields[4], fields[7] == "final"}, ""
}

func (p peers) sign(id, mandate, unit, actor string, items int) string {
	_, err := p.request("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: actor, Key: "customs", Kind: "inspect", Amount: items})
	return err
}

func (p peers) receive(id, site, sku string, units int) string {
	_, err := p.request("warehouse", wire.Command{Op: "receive", ID: "B~" + id, Site: site, SKU: sku, Units: units})
	// A consigned release is immutable and has its own receipt namespace.
	if err == "duplicate" {
		return ""
	}
	return err
}
