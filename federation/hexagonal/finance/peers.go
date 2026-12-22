package finance

import (
	"network/group/finance/treasury"
	"network/wire"
	"strconv"
	"strings"
)

type bridge struct{ call wire.Call }

func (p bridge) request(service string, c wire.Command) wire.Result {
	r := p.call(service, c)
	if r.Code == "offline" || r.Code == "lost" {
		return reply("deferred")
	}
	return r
}

func (p bridge) Unit(id string) (string, bool, string) {
	r := p.request("charter", wire.Command{Op: "unit", ID: id})
	if r.Code != "ok" {
		return "", false, r.Code
	}
	parts := strings.Split(r.Rows[id], ":")
	if len(parts) != 4 {
		return "", false, "mismatch"
	}
	return parts[0], parts[3] == "active", "ok"
}

func (p bridge) Sign(request, mandate, unit, holder, role string, principal int) string {
	return p.request("charter", wire.Command{
		Op: "sign", ID: request, Ref: mandate, Site: unit, Actor: holder, Key: "treasury", Kind: role, Amount: principal,
	}).Code
}

func (p bridge) payment(op, id string, i treasury.Instruction) string {
	return p.request("switchboard", wire.Command{
		Op: op, ID: id, Ref: i.Source, Key: i.Target, Kind: i.Channel, Amount: i.Principal, Tax: i.Toll,
	}).Code
}

func (p bridge) Commit(id string, i treasury.Instruction) string  { return p.payment("commit", id, i) }
func (p bridge) Find(id string, i treasury.Instruction) string    { return p.payment("find", id, i) }
func (p bridge) Reverse(id string, i treasury.Instruction) string { return p.payment("reverse", id, i) }

func (p bridge) Record(id string) (treasury.Instruction, string, string) {
	r := p.request("switchboard", wire.Command{Op: "record", ID: id})
	if r.Code != "ok" {
		return treasury.Instruction{}, "", r.Code
	}
	parts := strings.Split(r.Rows[id], ":")
	if len(parts) != 6 {
		return treasury.Instruction{}, "", "mismatch"
	}
	principal, ep := strconv.Atoi(parts[3])
	toll, et := strconv.Atoi(parts[4])
	if ep != nil || et != nil || strconv.Itoa(principal) != parts[3] || strconv.Itoa(toll) != parts[4] {
		return treasury.Instruction{}, "", "mismatch"
	}
	i := treasury.Instruction{Source: parts[0], Target: parts[1], Channel: parts[2], Principal: principal, Toll: toll}
	return i, parts[5], "ok"
}
