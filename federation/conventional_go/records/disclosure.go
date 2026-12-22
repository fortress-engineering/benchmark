package records

import (
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

type archive struct {
	Today     int
	Vaults    map[string]*vault
	Documents map[string]*document
	Holds     map[string]*hold
	Requests  map[string]*request
	Tickets   map[string]*ticket
}

type vault struct {
	Unit, Custodian, Status string
	Retention               int
}

type document struct {
	Vault, Filing, Sender, Status string
	Period, Protocol, Until       int
	Payload                       string
}

type hold struct {
	Document, Holder, Status string
}

// Disclosure administers the vault's independent copy of each public filing.
func Disclosure(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	a := &archive{Today: 1, Vaults: make(map[string]*vault), Documents: make(map[string]*document),
		Holds: make(map[string]*hold), Requests: make(map[string]*request), Tickets: make(map[string]*ticket)}
	return transact("disclosure", a, previous, c, call)
}

func (a *archive) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= a.Today {
			return result("stale")
		}
		if c.Day > 365000 {
			return result("invalid")
		}
		a.Today = c.Day
		return result("ok")
	case "collection":
		if a.Vaults[c.ID] != nil {
			return result("duplicate")
		}
		if c.Day < 1 || c.Day > 3650 {
			return result("invalid")
		}
		fields, reply := lookup(call, "charter", "unit", c.Site, 4)
		if reply.Code != "ok" {
			return reply
		}
		if fields[3] != "active" {
			return result("conflict")
		}
		a.Vaults[c.ID] = &vault{Unit: c.Site, Custodian: c.Actor, Retention: c.Day, Status: "open"}
		return result("ok")
	case "lock", "unlock", "inventory":
		return a.vaultCommand(c)
	case "capture":
		return a.capture(c, call)
	case "fetch", "document", "extend", "audit", "nominate", "rescue", "erase":
		d := a.Documents[c.ID]
		if d == nil {
			return result("missing")
		}
		return a.documentCommand(d, c, call)
	case "hold", "release", "restriction":
		return a.legalHold(c)
	case "request":
		return a.request(c)
	case "reject", "review", "sign", "revoke", "expire", "access":
		return a.review(c, call)
	case "view":
		return a.issue(c)
	case "read":
		return a.read(c)
	default:
		return result("unknown")
	}
}

func (a *archive) vaultCommand(c wire.Command) wire.Result {
	v := a.Vaults[c.ID]
	if v == nil {
		return result("missing")
	}
	switch c.Op {
	case "lock":
		if v.Status != "open" {
			return result("conflict")
		}
		v.Status = "locked"
	case "unlock":
		if v.Status != "locked" {
			return result("conflict")
		}
		v.Status = "open"
	case "inventory":
		var stored, erased int
		for _, d := range a.Documents {
			if d.Vault != c.ID {
				continue
			}
			if d.Payload != "" {
				stored++
			}
			if d.Status == "erased" {
				erased++
			}
		}
		return row(c.ID, "%s:%s:%d:%s:%d:%d", v.Unit, v.Custodian, v.Retention, v.Status, stored, erased)
	}
	return result("ok")
}

func (a *archive) capture(c wire.Command, call wire.Call) wire.Result {
	if a.Documents[c.ID] != nil {
		return result("duplicate")
	}
	v := a.Vaults[c.Ref]
	if v == nil {
		return result("missing")
	}
	if v.Status != "open" {
		return result("conflict")
	}
	for _, d := range a.Documents {
		if d.Filing == c.Key {
			return result("duplicate")
		}
	}
	fields, reply := lookup(call, "filing", "filing", c.Key, 8)
	if reply.Code != "ok" {
		return reply
	}
	if fields[4] != "accepted" && fields[4] != "superseded" {
		return result("waiting")
	}
	period, err := strconv.Atoi(fields[1])
	if err != nil || period < 1 || period > 365000 {
		return result("corrupt")
	}
	protocol, err := strconv.Atoi(fields[5])
	if err != nil || (protocol != 1 && protocol != 2) {
		return result("corrupt")
	}
	a.Documents[c.ID] = &document{Vault: c.Ref, Filing: c.Key, Sender: fields[0],
		Period: period, Protocol: protocol, Status: "indexed"}
	return result("ok")
}

func (d *document) matches(payload string) bool {
	header, _, _ := strings.Cut(payload, ";")
	fields := strings.Split(header, ",")
	if len(fields) != 6 || fields[0] != strconv.Itoa(d.Protocol) || fields[1] != d.Sender ||
		fields[3] != strconv.Itoa(d.Period) {
		return false
	}
	count, err := strconv.Atoi(fields[5])
	return err == nil && count > 0 && count == strings.Count(payload, ";")
}

func (a *archive) documentCommand(d *document, c wire.Command, call wire.Call) wire.Result {
	v := a.Vaults[d.Vault]
	switch c.Op {
	case "fetch":
		if d.Status != "indexed" {
			return result("conflict")
		}
		reply := call("filing", wire.Command{Op: "payload", ID: d.Filing})
		if reply.Code != "ok" {
			return reply
		}
		payload := reply.Rows[d.Filing]
		if !d.matches(payload) {
			return result("corrupt")
		}
		d.Payload, d.Until, d.Status = payload, a.Today+v.Retention, "stored"
	case "document":
		return row(c.ID, "%s:%s:%s:%d:%d:%s:%d:%d", d.Vault, d.Filing, d.Sender, d.Period, d.Protocol, d.Status, d.Until, a.activeHolds(c.ID))
	case "extend":
		if d.Status != "stored" {
			return result("conflict")
		}
		if c.Day < 1 || c.Day > 365000 {
			return result("invalid")
		}
		if c.Day <= d.Until {
			return result("stale")
		}
		d.Until = c.Day
	case "audit":
		entries := make(map[string]string)
		for id, t := range a.Tickets {
			req := a.Requests[t.Request]
			if req.Document == c.ID {
				entries[id] = fmt.Sprintf("%s:%s:%s:%d", t.Request, req.Recipient, req.Kind, t.Day)
			}
		}
		return rows(entries)
	case "nominate":
		if d.Status != "stored" {
			return result("conflict")
		}
		if c.Actor != v.Custodian {
			return result("denied")
		}
		if a.Today <= d.Until {
			return result("early")
		}
		if a.activeHolds(c.ID) > 0 {
			return result("held")
		}
		for _, req := range a.Requests {
			if req.Document == c.ID && req.pending() {
				return result("pending")
			}
		}
		d.Status = "retiring"
	case "rescue", "erase":
		if d.Status != "retiring" {
			return result("conflict")
		}
		if c.Actor == v.Custodian {
			return result("separation")
		}
		if c.Op == "rescue" {
			d.Status = "stored"
		} else {
			d.Payload, d.Status = "", "erased"
		}
	}
	return result("ok")
}

func (a *archive) activeHolds(id string) int {
	count := 0
	for _, h := range a.Holds {
		if h.Document == id && h.Status == "active" {
			count++
		}
	}
	return count
}

func (a *archive) legalHold(c wire.Command) wire.Result {
	h := a.Holds[c.ID]
	if c.Op == "hold" {
		if h != nil {
			return result("duplicate")
		}
		d := a.Documents[c.Ref]
		if d == nil {
			return result("missing")
		}
		if d.Status != "stored" {
			return result("conflict")
		}
		if c.Actor == a.Vaults[d.Vault].Custodian {
			return result("separation")
		}
		a.Holds[c.ID] = &hold{Document: c.Ref, Holder: c.Actor, Status: "active"}
		return result("ok")
	}
	if h == nil {
		return result("missing")
	}
	if c.Op == "restriction" {
		return row(c.ID, "%s:%s:%s", h.Document, h.Holder, h.Status)
	}
	if h.Status != "active" {
		return result("conflict")
	}
	if h.Holder != c.Actor {
		return result("denied")
	}
	h.Status = "released"
	return result("ok")
}
