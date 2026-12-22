package field

import (
	"network/wire"
	"strconv"
	"strings"
)

// Only this adapter knows the layout of asset and roster projections.
type directory struct {
	call wire.Call
}

func (d directory) row(authority, op, id string, width int) ([]string, string) {
	r := d.call(authority, wire.Command{Op: op, ID: id})
	switch r.Code {
	case "lost", "offline":
		return nil, "deferred"
	case "ok":
		fields := strings.Split(r.Rows[id], ":")
		if len(fields) != width {
			return nil, "mismatch"
		}
		return fields, "ok"
	default:
		return nil, r.Code
	}
}

func (d directory) asset(id string) (registeredAsset, string) {
	fields, code := d.row("assets", "register", id, 7)
	if code != "ok" {
		return registeredAsset{}, code
	}
	return registeredAsset{Unit: fields[2], Active: fields[5] == "active"}, "ok"
}

func (d directory) credential(id string) (credential, string) {
	fields, code := d.row("roster", "credential", id, 4)
	if code != "ok" {
		return credential{}, code
	}
	day, err := strconv.Atoi(fields[2])
	if err != nil {
		return credential{}, "mismatch"
	}
	return credential{Worker: fields[0], Activity: fields[1], Through: day, Current: fields[3] == "current"}, "ok"
}
