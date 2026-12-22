package projects

import (
	"network/group/projects/internal/application"
	"network/wire"
	"strconv"
	"strings"
)

type peers struct{ call wire.Call }

func (p peers) request(service string, c wire.Command) (map[string]string, string) {
	reply := p.call(service, c)
	switch reply.Code {
	case "ok":
		return reply.Rows, ""
	case "offline", "lost":
		return nil, "deferred"
	default:
		return nil, reply.Code
	}
}

func (p peers) fields(service, op, id string, count int) ([]string, string) {
	rows, reason := p.request(service, wire.Command{Op: op, ID: id})
	if reason != "" {
		return nil, reason
	}
	fields := strings.Split(rows[id], ":")
	if len(fields) != count {
		panic("invalid " + service + "." + op + " projection")
	}
	return fields, ""
}

func number(field string) int {
	value, err := strconv.Atoi(field)
	if err != nil {
		panic("invalid numeric projection")
	}
	return value
}

func (p peers) Unit(site string) (application.Unit, string) {
	f, reason := p.fields("charter", "unit", site, 4)
	if reason != "" {
		return application.Unit{}, reason
	}
	return application.Unit{Company: f[0], Status: f[3]}, ""
}

func (p peers) SignProject(id, actor, mandate, unit string, cost int) string {
	_, reason := p.request("charter", wire.Command{Op: "sign", ID: id, Actor: actor, Ref: mandate, Site: unit, Key: "project", Kind: "procure", Amount: cost})
	return reason
}

func (p peers) SignAsset(id, actor, mandate, unit string, cost int) string {
	_, reason := p.request("charter", wire.Command{Op: "sign", ID: id, Actor: actor, Ref: mandate, Site: unit, Key: "assets", Kind: "procure", Amount: cost})
	return reason
}

func (p peers) Shift(key string) (application.Shift, string) {
	f, reason := p.fields("roster", "record", key, 10)
	if reason != "" {
		return application.Shift{}, reason
	}
	return application.Shift{Company: f[3], Wage: number(f[7]), Hours: number(f[8])}, ""
}

func (p peers) Journal(key string) (application.Journal, string) {
	f, reason := p.fields("plant", "entry", key, 7)
	if reason != "" {
		return application.Journal{}, reason
	}
	return application.Journal{Materials: number(f[5]), Labor: number(f[6])}, ""
}

func (p peers) Transfer(key string) (application.Transfer, string) {
	f, reason := p.fields("treasury", "wire", key, 8)
	if reason != "" {
		return application.Transfer{}, reason
	}
	return application.Transfer{Principal: number(f[1]), Toll: number(f[2]), Status: f[7]}, ""
}

func (p peers) Certificate(project string) (application.Certificate, string) {
	f, reason := p.fields("project", "certificate", project, 7)
	if reason != "" {
		return application.Certificate{}, reason
	}
	return application.Certificate{Company: f[0], Unit: f[1], Actual: number(f[5]), Manager: f[6]}, ""
}
