// Package model defines the retained record and the legal conditions on its use.
package model

import (
	"strconv"
	"strings"
)

type Vault struct {
	Unit, Custodian, Status string
	Retention               int
}

func (v *Vault) Lock() string {
	if v.Status != "open" {
		return "conflict"
	}
	v.Status = "locked"
	return ""
}

func (v *Vault) Unlock() string {
	if v.Status != "locked" {
		return "conflict"
	}
	v.Status = "open"
	return ""
}

type Document struct {
	Vault, Filing, Sender, Status string
	Period, Protocol, Until       int
	Payload                       string
}

func (d *Document) Store(payload string, today, retention int) string {
	if d.Status != "indexed" {
		return "conflict"
	}
	segments := strings.Split(payload, ";")
	header := strings.Split(segments[0], ",")
	if len(header) != 6 || header[0] != strconv.Itoa(d.Protocol) || header[1] != d.Sender || header[3] != strconv.Itoa(d.Period) {
		return "corrupt"
	}
	count, err := strconv.Atoi(header[5])
	if err != nil || count < 1 || count != len(segments)-1 {
		return "corrupt"
	}
	d.Payload, d.Until, d.Status = payload, today+retention, "stored"
	return ""
}

func (d *Document) Extend(day int) string {
	if d.Status != "stored" {
		return "conflict"
	}
	if day < 1 || day > 365000 {
		return "invalid"
	}
	if day <= d.Until {
		return "stale"
	}
	d.Until = day
	return ""
}

type Hold struct {
	Document, Holder, Status string
}

func (h *Hold) Release(actor string) string {
	if h.Status != "active" {
		return "conflict"
	}
	if actor != h.Holder {
		return "denied"
	}
	h.Status = "released"
	return ""
}

func (d *Document) Nominate(actor, custodian string, today, holds int, pending bool) string {
	if d.Status != "stored" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	if today <= d.Until {
		return "early"
	}
	if holds > 0 {
		return "held"
	}
	if pending {
		return "pending"
	}
	d.Status = "retiring"
	return ""
}

func (d *Document) Rescue(actor, custodian string) string {
	if d.Status != "retiring" {
		return "conflict"
	}
	if actor == custodian {
		return "separation"
	}
	d.Status = "stored"
	return ""
}

func (d *Document) Erase(actor, custodian string) string {
	if d.Status != "retiring" {
		return "conflict"
	}
	if actor == custodian {
		return "separation"
	}
	d.Status, d.Payload = "erased", ""
	return ""
}
