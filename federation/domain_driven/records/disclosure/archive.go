// Package disclosure owns the retention and release of independently
// stored evidence. The archive ensures identity uniqueness across vaults.
package disclosure

import (
	"fmt"
	"network/wire"
)

type Archive struct {
	Today  int
	Vaults map[string]*vault
}

func NewArchive() *Archive { return &Archive{Today: 1, Vaults: make(map[string]*vault)} }

func (a *Archive) advance(day int) string {
	if day <= a.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	a.Today = day
	return ""
}

func (a *Archive) collect(c wire.Command, peers sources) string {
	if a.Vaults[c.ID] != nil {
		return "duplicate"
	}
	if c.Day < 1 || c.Day > 3650 {
		return "invalid"
	}
	if err := peers.activeUnit(c.Site); err != "" {
		return err
	}
	a.Vaults[c.ID] = &vault{Unit: c.Site, Custodian: c.Actor, Retention: c.Day, Status: "open",
		Documents: make(map[string]*document)}
	return ""
}

// These lookup paths are derived from the aggregates. No second copy of a
// filing payload or recipient's use history must be reconciled at disposal.
func (a *Archive) document(id string) (string, *vault, *document) {
	for key, v := range a.Vaults {
		if d := v.Documents[id]; d != nil {
			return key, v, d
		}
	}
	return "", nil, nil
}

func (a *Archive) captured(key string) bool {
	for _, v := range a.Vaults {
		for _, d := range v.Documents {
			if d.Filing == key {
				return true
			}
		}
	}
	return false
}

func (a *Archive) hold(id string) (string, *hold) {
	for _, v := range a.Vaults {
		for key, d := range v.Documents {
			if h := d.Holds[id]; h != nil {
				return key, h
			}
		}
	}
	return "", nil
}

func (a *Archive) request(id string) (string, *vault, *request) {
	for _, v := range a.Vaults {
		for key, d := range v.Documents {
			if r := d.Requests[id]; r != nil {
				return key, v, r
			}
		}
	}
	return "", nil, nil
}

func (a *Archive) ticket(id string) (*document, *request) {
	for _, v := range a.Vaults {
		for _, d := range v.Documents {
			for _, r := range d.Requests {
				if _, ok := r.Tickets[id]; ok {
					return d, r
				}
			}
		}
	}
	return nil, nil
}

func result(code string) wire.Result {
	if code == "" {
		code = "ok"
	}
	return wire.Result{Code: code}
}

func row(id, value string) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: value}}
}

func (a *Archive) Execute(c wire.Command, call wire.Call) wire.Result {
	peers := sources{call}
	switch c.Op {
	case "advance":
		return result(a.advance(c.Day))
	case "collection":
		return result(a.collect(c, peers))
	case "lock", "unlock", "inventory":
		v := a.Vaults[c.ID]
		if v == nil {
			return result("missing")
		}
		if c.Op == "lock" {
			return result(v.lock())
		}
		if c.Op == "unlock" {
			return result(v.unlock())
		}
		return v.inventory(c.ID)
	case "capture":
		if _, _, d := a.document(c.ID); d != nil {
			return result("duplicate")
		}
		v := a.Vaults[c.Ref]
		if v == nil {
			return result("missing")
		}
		return result(v.capture(c.ID, c.Key, a.captured(c.Key), func() (filingIndex, string) {
			return peers.index(c.Key)
		}))
	case "hold":
		if _, h := a.hold(c.ID); h != nil {
			return result("duplicate")
		}
		_, v, d := a.document(c.Ref)
		if d == nil {
			return result("missing")
		}
		return result(d.placeHold(c.ID, c.Actor, v.Custodian))
	case "release", "restriction":
		id, h := a.hold(c.ID)
		if h == nil {
			return result("missing")
		}
		if c.Op == "release" {
			return result(h.release(c.Actor))
		}
		return row(c.ID, fmt.Sprintf("%s:%s:%s", id, h.Holder, h.Status))
	case "fetch", "extend", "nominate", "rescue", "erase", "document", "audit":
		return a.manageDocument(c, peers)
	case "request", "view", "read", "reject", "review", "sign", "revoke", "expire", "access":
		return a.manageAccess(c, peers)
	}
	return result("unknown")
}

func (a *Archive) manageDocument(c wire.Command, peers sources) wire.Result {
	id, v, d := a.document(c.ID)
	if d == nil {
		return result("missing")
	}
	switch c.Op {
	case "fetch":
		return result(d.fetch(a.Today, v.Retention, func() (string, string) { return peers.payload(d.Filing) }))
	case "extend":
		return result(d.extend(c.Day))
	case "nominate":
		return result(d.nominate(c.Actor, v.Custodian, a.Today))
	case "rescue":
		return result(d.rescue(c.Actor, v.Custodian))
	case "erase":
		return result(d.erase(c.Actor, v.Custodian))
	case "audit":
		return d.audit()
	}
	return row(c.ID, fmt.Sprintf("%s:%s:%s:%d:%d:%s:%d:%d", id, d.Filing, d.Sender, d.Period, d.Protocol, d.Status, d.Until, d.activeHolds()))
}

func (a *Archive) manageAccess(c wire.Command, peers sources) wire.Result {
	switch c.Op {
	case "request":
		if _, _, r := a.request(c.ID); r != nil {
			return result("duplicate")
		}
		_, v, d := a.document(c.Ref)
		if d == nil {
			return result("missing")
		}
		return result(v.requestAccess(c.ID, c.Ref, c.Actor, c.Kind, c.Day, c.Units, a.Today))
	case "view":
		if _, r := a.ticket(c.ID); r != nil {
			return result("duplicate")
		}
		_, _, r := a.request(c.Ref)
		if r == nil {
			return result("missing")
		}
		return result(r.issue(c.ID, c.Actor, a.Today))
	case "read":
		d, r := a.ticket(c.ID)
		if r == nil {
			return result("missing")
		}
		if err := r.allowRead(c.ID, c.Actor, a.Today); err != "" {
			return result(err)
		}
		if r.Kind == "summary" {
			return d.summary()
		}
		return row(c.ID, d.Payload)
	}
	id, v, r := a.request(c.ID)
	if r == nil {
		return result("missing")
	}
	switch c.Op {
	case "reject":
		return result(r.reject(c.Actor, v.Custodian))
	case "review":
		return result(r.review(c.Actor, v.Custodian, a.Today))
	case "sign":
		return result(r.sign(c.Actor, v.Custodian, a.Today, func(views int) string {
			return peers.authorize(c.ID, c.Ref, c.Actor, v.Unit, views)
		}))
	case "revoke":
		return result(r.revoke(c.Actor, v.Custodian))
	case "expire":
		return result(r.expire(a.Today))
	}
	return row(c.ID, fmt.Sprintf("%s:%s:%s:%d:%d:%d:%s", id, r.Recipient, r.Kind, r.Expiry, r.Views, len(r.Tickets), r.Status))
}

func (v *vault) inventory(id string) wire.Result {
	stored, erased := 0, 0
	for _, d := range v.Documents {
		if d.Payload != "" {
			stored++
		}
		if d.Status == "erased" {
			erased++
		}
	}
	return row(id, fmt.Sprintf("%s:%s:%d:%s:%d:%d", v.Unit, v.Custodian, v.Retention, v.Status, stored, erased))
}

func (d *document) audit() wire.Result {
	rows := make(map[string]string)
	for key, r := range d.Requests {
		for id, day := range r.Tickets {
			rows[id] = fmt.Sprintf("%s:%s:%s:%d", key, r.Recipient, r.Kind, day)
		}
	}
	return wire.Result{Code: "ok", Rows: rows}
}
