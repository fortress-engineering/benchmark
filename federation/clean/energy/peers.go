package energy

import (
	"network/group/energy/internal/grid"
	"network/group/energy/internal/market"
	"network/group/energy/internal/metering"
	"network/wire"
	"strconv"
	"strings"
)

type peers struct{ call wire.Call }

func transportCode(result wire.Result) string {
	switch result.Code {
	case "offline", "lost":
		return "deferred"
	case "ok":
		return ""
	case "":
		return "disputed"
	default:
		return result.Code
	}
}

func (p peers) read(service, op, id string, width int) ([]string, string) {
	result := p.call(service, wire.Command{Op: op, ID: id})
	if code := transportCode(result); code != "" {
		return nil, code
	}
	fields := strings.Split(result.Rows[id], ":")
	if len(fields) != width {
		return nil, "disputed"
	}
	return fields, ""
}

func (p peers) Facility(id string) (metering.Facility, string) {
	fields, code := p.read("outage", "facility", id, 7)
	if code != "" {
		return metering.Facility{}, code
	}
	return metering.Facility{Unit: fields[1], Status: fields[5]}, ""
}

func (p peers) UnitStatus(id string) (string, string) {
	fields, code := p.read("charter", "unit", id, 4)
	if code != "" {
		return "", code
	}
	return fields[3], ""
}

func (p peers) Sign(round, actor, mandate, unit string, volume int) string {
	return transportCode(p.call("charter", wire.Command{
		Op: "sign", ID: round, Actor: actor, Ref: mandate, Site: unit, Key: "grid", Kind: "procure", Amount: volume,
	}))
}

func (p peers) Consumption(id string) (market.Consumption, string) {
	fields, code := p.read("metering", "consumption", id, 8)
	if code != "" {
		return market.Consumption{}, code
	}
	values := [6]int{}
	for i, text := range fields[2:] {
		n, err := strconv.Atoi(text)
		if err != nil || n < 0 {
			return market.Consumption{}, "disputed"
		}
		values[i] = n
	}
	return market.Consumption{Unit: fields[0], Facility: fields[1], First: values[0], Last: values[1], Import: values[2], Export: values[3], Estimates: values[5]}, ""
}

func (p peers) Wire(id string) (grid.Transfer, string) {
	fields, code := p.read("treasury", "wire", id, 8)
	if code != "" {
		return grid.Transfer{}, code
	}
	n, err := strconv.Atoi(fields[1])
	if err != nil || n <= 0 {
		return grid.Transfer{}, "disputed"
	}
	return grid.Transfer{Principal: n, Status: fields[7]}, ""
}
