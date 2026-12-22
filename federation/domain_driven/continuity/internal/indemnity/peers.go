package indemnity

import (
	"network/wire"
	"strconv"
	"strings"
)

// Translate peer projections into local evidence. No peer storage is shared.
type gateway struct {
	call wire.Call
}

func (g gateway) contact(service string, command wire.Command) wire.Result {
	reply := g.call(service, command)
	if reply.Code == "lost" || reply.Code == "offline" {
		return wire.Result{Code: "deferred"}
	}
	return reply
}

func (g gateway) sign(s signature) string {
	return g.contact("charter", wire.Command{
		Op: "sign", ID: s.Request, Actor: s.Actor, Ref: s.Mandate, Site: s.Unit,
		Key: "cover", Kind: s.Role, Amount: int(s.Amount),
	}).Code
}

func (g gateway) read(service, operation, id string, count int) ([]string, string) {
	r := g.contact(service, wire.Command{Op: operation, ID: id})
	if r.Code != "ok" {
		return nil, r.Code
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != count {
		return nil, "mismatch"
	}
	return fields, "ok"
}

func (g gateway) activeUnit(id string) (bool, string) {
	fields, code := g.read("charter", "unit", id, 4)
	if code != "ok" {
		return false, code
	}
	return fields[3] == "active", "ok"
}

func (g gateway) finding(id string) (finding, string) {
	fields, code := g.read("outage", "finding", id, 7)
	if code != "ok" {
		return finding{}, code
	}
	var values [5]int64
	for i, v := range fields[2:] {
		amount, err := strconv.ParseInt(v, 10, 64)
		if err != nil || amount < 0 {
			return finding{}, "mismatch"
		}
		values[i] = amount
	}
	return finding{
		Asset: fields[0], Unit: fields[1], Opened: int(values[0]), Closed: int(values[1]),
		Excess: int(values[2]), Cost: values[3], Loss: values[4],
	}, "ok"
}

func (g gateway) remittance(id string) (remittance, string) {
	fields, code := g.read("treasury", "wire", id, 8)
	if code != "ok" {
		return remittance{}, code
	}
	amount, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || amount <= 0 {
		return remittance{}, "mismatch"
	}
	return remittance{Final: fields[7] == "final", Principal: amount}, "ok"
}
