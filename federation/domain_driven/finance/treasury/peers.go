package treasury

import (
	"fmt"
	"network/wire"
	"strings"
)

// Translate both remote protocols here. No charter or clearing house
// storage type crosses into the cash book.
type peers struct{ call wire.Call }

func (p peers) request(service string, cmd wire.Command) wire.Result {
	reply := p.call(service, cmd)
	if reply.Code == "offline" || reply.Code == "lost" {
		return wire.Result{Code: "deferred"}
	}
	return reply
}

func (p peers) activeCompany(unit string) (string, string) {
	reply := p.request("charter", wire.Command{Op: "unit", ID: unit})
	if reply.Code != "ok" {
		return "", reply.Code
	}
	fields := strings.Split(reply.Rows[unit], ":")
	if len(fields) != 4 || fields[0] == "" || fields[3] != "active" {
		return "", "conflict"
	}
	return fields[0], "ok"
}

func (p peers) authorize(id, mandate, unit, actor, role string, amount int) string {
	return p.request("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit,
		Actor: actor, Key: "treasury", Kind: role, Amount: amount}).Code
}

func (p peers) send(op string, i instruction) string {
	return p.request("switchboard", wire.Command{Op: op, ID: i.ID, Ref: i.Source,
		Key: i.Target, Kind: i.Channel, Amount: i.Principal, Tax: i.Toll}).Code
}

func (p peers) commit(i instruction) string  { return p.send("commit", i) }
func (p peers) find(i instruction) string    { return p.send("find", i) }
func (p peers) reverse(i instruction) string { return p.send("reverse", i) }

func (p peers) record(i instruction) (string, string) {
	reply := p.request("switchboard", wire.Command{Op: "record", ID: i.ID})
	if reply.Code != "ok" {
		return "", reply.Code
	}
	prefix := fmt.Sprintf("%s:%s:%s:%d:%d:", i.Source, i.Target, i.Channel, i.Principal, i.Toll)
	status, matches := strings.CutPrefix(reply.Rows[i.ID], prefix)
	if !matches {
		return "", "mismatch"
	}
	return status, "ok"
}
