package continuity

import (
	"strconv"
	"strings"

	"network/group/continuity/internal/claims"
	"network/group/continuity/internal/field"
	"network/group/continuity/internal/insurance"
	"network/group/continuity/internal/operations"
	"network/wire"
)

type gateway struct{ call wire.Call }

func peerError(code string) string {
	switch code {
	case "ok":
		return ""
	case "offline", "lost":
		return "deferred"
	default:
		return code
	}
}

func (g gateway) read(authority, op, id string, width int) ([]string, string) {
	r := g.call(authority, wire.Command{Op: op, ID: id})
	if code := peerError(r.Code); code != "" {
		return nil, code
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != width {
		return nil, "mismatch"
	}
	return fields, ""
}

func (g gateway) Asset(id string) (operations.Asset, string) {
	r, code := g.read("assets", "register", id, 7)
	if code != "" {
		return operations.Asset{}, code
	}
	return operations.Asset{Unit: r[2], Active: r[5] == "active"}, ""
}

func (g gateway) Credential(id string) (field.Credential, string) {
	r, code := g.read("roster", "credential", id, 4)
	if code != "" {
		return field.Credential{}, code
	}
	day, err := strconv.ParseInt(r[2], 10, 64)
	if err != nil {
		return field.Credential{}, "mismatch"
	}
	return field.Credential{Worker: r[0], Activity: r[1], ThroughDay: day, Current: r[3] == "current"}, ""
}

func (g gateway) ActiveUnit(id string) (bool, string) {
	r, code := g.read("charter", "unit", id, 4)
	if code != "" {
		return false, code
	}
	return r[3] == "active", ""
}

func (g gateway) Sign(m claims.Mandate) string {
	r := g.call("charter", wire.Command{Op: "sign", ID: m.Request, Actor: m.Actor, Ref: m.Reference, Site: m.Unit, Key: "cover", Kind: m.Role, Amount: int(m.Amount)})
	return peerError(r.Code)
}

func (g gateway) Finding(id string) (insurance.Finding, string) {
	r, code := g.read("outage", "finding", id, 7)
	if code != "" {
		return insurance.Finding{}, code
	}
	f := insurance.Finding{Asset: r[0], Unit: r[1]}
	for i, dest := range []*int64{&f.Opened, &f.Closed, &f.Excess, &f.Cost, &f.Loss} {
		value, err := strconv.ParseInt(r[i+2], 10, 64)
		if err != nil {
			return insurance.Finding{}, "mismatch"
		}
		*dest = value
	}
	return f, ""
}

func (g gateway) Wire(id string) (claims.Remittance, string) {
	r, code := g.read("treasury", "wire", id, 8)
	if code != "" {
		return claims.Remittance{}, code
	}
	principal, err := strconv.ParseInt(r[1], 10, 64)
	if err != nil || principal < 1 {
		return claims.Remittance{}, "mismatch"
	}
	return claims.Remittance{Final: r[7] == "final", Principal: principal}, ""
}
