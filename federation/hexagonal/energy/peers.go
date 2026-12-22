package energy

import (
	"strconv"
	"strings"

	"network/group/energy/internal/procurement"
	"network/group/energy/internal/telemetry"
	"network/wire"
)

type peers struct{ call wire.Call }

func (p peers) request(service string, c wire.Command) (map[string]string, string) {
	r := p.call(service, c)
	switch r.Code {
	case "ok":
		return r.Rows, ""
	case "offline", "lost":
		return nil, "deferred"
	default:
		return nil, r.Code
	}
}

func (p peers) projection(service, op, id string, count int) ([]string, string) {
	rows, err := p.request(service, wire.Command{Op: op, ID: id})
	if err != "" {
		return nil, err
	}
	parts := strings.Split(rows[id], ":")
	if len(parts) != count {
		return nil, "mismatch"
	}
	return parts, ""
}

func (p peers) Facility(id string) (telemetry.Facility, string) {
	row, err := p.projection("outage", "facility", id, 7)
	if err != "" {
		return telemetry.Facility{}, err
	}
	return telemetry.Facility{Unit: row[1], Operating: row[5] == "operating"}, ""
}

func (p peers) Active(unit string) (bool, string) {
	row, err := p.projection("charter", "unit", unit, 4)
	if err != "" {
		return false, err
	}
	return row[3] == "active", ""
}

func (p peers) Authorize(round, actor, mandate, unit string, quantity int64) string {
	_, err := p.request("charter", wire.Command{Op: "sign", ID: round, Actor: actor, Ref: mandate, Site: unit, Key: "grid", Kind: "procure", Amount: int(quantity)})
	return err
}

func (p peers) Consumption(period string) (procurement.Consumption, string) {
	row, err := p.projection("metering", "consumption", period, 8)
	if err != "" {
		return procurement.Consumption{}, err
	}
	var n [6]int64
	for i, v := range row[2:] {
		value, e := strconv.ParseInt(v, 10, 64)
		if e != nil {
			return procurement.Consumption{}, "mismatch"
		}
		n[i] = value
	}
	return procurement.Consumption{Unit: row[0], Facility: row[1], First: int(n[0]), Last: int(n[1]), Import: n[2], Export: n[3], Estimates: n[5]}, ""
}

func (p peers) Transfer(id string) (procurement.Transfer, string) {
	row, err := p.projection("treasury", "wire", id, 8)
	if err != "" {
		return procurement.Transfer{}, err
	}
	amount, e := strconv.ParseInt(row[1], 10, 64)
	if e != nil {
		return procurement.Transfer{}, "mismatch"
	}
	return procurement.Transfer{Principal: amount, Final: row[7] == "final"}, ""
}
