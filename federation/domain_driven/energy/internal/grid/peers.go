package grid

import (
	"strconv"
	"strings"

	"network/wire"
)

// Translate peer-specific requests, projections and availability failures
// here. The aggregate sees quantities and decisions, never remote rows.
type peers struct{ call wire.Call }

func (p peers) request(service string, c wire.Command) wire.Result {
	reply := p.call(service, c)
	if reply.Code == "offline" || reply.Code == "lost" {
		return wire.Result{Code: "deferred"}
	}
	return reply
}

func (p peers) row(service, op, id string, size int) ([]string, string) {
	reply := p.request(service, wire.Command{Op: op, ID: id})
	if reply.Code != "ok" {
		return nil, reply.Code
	}
	fields := strings.Split(reply.Rows[id], ":")
	if len(fields) != size {
		return nil, "invalid"
	}
	return fields, "ok"
}

func (p peers) activeUnit(unit string) string {
	fields, code := p.row("charter", "unit", unit, 4)
	if code != "ok" {
		return code
	}
	if fields[3] != "active" {
		return "conflict"
	}
	return "ok"
}

func (p peers) sign(id, actor, mandate, unit string, quantity int) string {
	return p.request("charter", wire.Command{
		Op: "sign", ID: id, Actor: actor, Ref: mandate, Site: unit, Key: "grid", Kind: "procure", Amount: quantity,
	}).Code
}

func (p peers) usage(period string) (consumption, string) {
	fields, code := p.row("metering", "consumption", period, 8)
	if code != "ok" {
		return consumption{}, code
	}
	u := consumption{Unit: fields[0], Facility: fields[1]}
	for i, v := range []*int{&u.First, &u.Last, &u.Import, &u.Export, &u.Peak, &u.Estimates} {
		n, err := strconv.Atoi(fields[i+2])
		if err != nil || n < 0 {
			return consumption{}, "invalid"
		}
		*v = n
	}
	return u, "ok"
}

func (p peers) principal(id string) (int, string) {
	fields, code := p.row("treasury", "wire", id, 8)
	if code != "ok" {
		return 0, code
	}
	if fields[7] != "final" {
		return 0, "waiting"
	}
	amount, err := strconv.Atoi(fields[1])
	if err != nil || amount <= 0 {
		return 0, "invalid"
	}
	return amount, "ok"
}
