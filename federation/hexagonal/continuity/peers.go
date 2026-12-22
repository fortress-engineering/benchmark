package continuity

import (
	"network/group/continuity/internal/field"
	"network/group/continuity/internal/insurance"
	"network/wire"
	"strconv"
	"strings"
)

type peer wire.Call

func (p peer) request(service string, c wire.Command) (map[string]string, string) {
	reply := p(service, c)
	switch reply.Code {
	case "ok":
		return reply.Rows, ""
	case "offline", "lost":
		return nil, "deferred"
	case "":
		return nil, "mismatch"
	default:
		return nil, reply.Code
	}
}

func (p peer) read(service, op, id string, width int) ([]string, string) {
	rows, code := p.request(service, wire.Command{Op: op, ID: id})
	if code != "" {
		return nil, code
	}
	values := strings.Split(rows[id], ":")
	if len(values) != width {
		return nil, "mismatch"
	}
	return values, ""
}

func (p peer) Asset(id string) (field.Asset, string) {
	v, code := p.read("assets", "register", id, 7)
	if code != "" {
		return field.Asset{}, code
	}
	return field.Asset{Unit: v[2], Active: v[5] == "active"}, ""
}

func (p peer) Credential(key string) (field.Credential, string) {
	v, code := p.read("roster", "credential", key, 4)
	if code != "" {
		return field.Credential{}, code
	}
	through, err := strconv.ParseInt(v[2], 10, 64)
	if err != nil {
		return field.Credential{}, "mismatch"
	}
	return field.Credential{Worker: v[0], Activity: v[1], Through: through, Current: v[3] == "current"}, ""
}

func (p peer) ActiveUnit(id string) (bool, string) {
	v, code := p.read("charter", "unit", id, 4)
	if code != "" {
		return false, code
	}
	return v[3] == "active", ""
}

func (p peer) Sign(s insurance.Signature) string {
	_, code := p.request("charter", wire.Command{Op: "sign", ID: s.Request, Ref: s.Mandate, Site: s.Unit, Actor: s.Actor, Key: "cover", Kind: s.Role, Amount: int(s.Amount)})
	return code
}

func (p peer) Finding(id string) (insurance.Finding, string) {
	v, code := p.read("outage", "finding", id, 7)
	if code != "" {
		return insurance.Finding{}, code
	}
	f := insurance.Finding{Asset: v[0], Unit: v[1]}
	for index, target := range map[int]*int64{2: &f.Opened, 3: &f.Closed, 5: &f.Cost, 6: &f.Loss} {
		value, err := strconv.ParseInt(v[index], 10, 64)
		if err != nil {
			return insurance.Finding{}, "mismatch"
		}
		*target = value
	}
	return f, ""
}

func (p peer) Transfer(id string) (insurance.Transfer, string) {
	v, code := p.read("treasury", "wire", id, 8)
	if code != "" {
		return insurance.Transfer{}, code
	}
	principal, err := strconv.ParseInt(v[1], 10, 64)
	if err != nil || principal <= 0 {
		return insurance.Transfer{}, "mismatch"
	}
	return insurance.Transfer{Principal: principal, Final: v[7] == "final"}, ""
}
