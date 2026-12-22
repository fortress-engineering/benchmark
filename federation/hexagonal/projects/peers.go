package projects

import (
	"strconv"
	"strings"

	"network/group/projects/internal/capital"
	"network/wire"
)

type peers struct{ call wire.Call }

func (p peers) request(service string, c wire.Command) wire.Result {
	reply := p.call(service, c)
	if reply.Code == "lost" || reply.Code == "offline" {
		return result("deferred")
	}
	return reply
}

func (p peers) read(service, op, id string, width int) ([]string, string) {
	r := p.request(service, wire.Command{Op: op, ID: id})
	if r.Code != "ok" {
		return nil, r.Code
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != width {
		panic("bad projection from " + service)
	}
	return fields, "ok"
}

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		panic(err)
	}
	return n
}

func (p peers) Unit(id string) (string, bool, string) {
	f, code := p.read("charter", "unit", id, 4)
	if code != "ok" {
		return "", false, code
	}
	return f[0], f[3] == "active", "ok"
}

func (p peers) SignRelease(id, actor, mandate, unit string, cost int) string {
	return p.request("charter", wire.Command{Op: "sign", ID: id, Actor: actor, Ref: mandate, Site: unit, Key: "project", Kind: "procure", Amount: cost}).Code
}

func (p peers) Shift(key string) (string, int, int, string) {
	f, code := p.read("roster", "record", key, 10)
	if code != "ok" {
		return "", 0, 0, code
	}
	return f[3], number(f[7]), number(f[8]), "ok"
}

func (p peers) Entry(key string) (int, int, string) {
	f, code := p.read("plant", "entry", key, 7)
	if code != "ok" {
		return 0, 0, code
	}
	return number(f[5]), number(f[6]), "ok"
}

func (p peers) Payment(key string) (int, int, bool, string) {
	f, code := p.read("treasury", "wire", key, 8)
	if code != "ok" {
		return 0, 0, false, code
	}
	return number(f[1]), number(f[2]), f[7] == "final", "ok"
}

func (p peers) Certificate(project string) (capital.Certificate, string) {
	f, code := p.read("project", "certificate", project, 7)
	if code != "ok" {
		return capital.Certificate{}, code
	}
	return capital.Certificate{Company: f[0], Unit: f[1], Actual: number(f[5]), Manager: f[6]}, "ok"
}

func (p peers) SignCommission(id, actor, mandate, unit string, amount int) string {
	return p.request("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Actor: actor, Site: unit, Key: "assets", Kind: "procure", Amount: amount}).Code
}
