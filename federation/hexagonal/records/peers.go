package records

import (
	"strconv"
	"strings"

	"network/group/records/internal/disclosure"
	"network/group/records/internal/filing"
	"network/wire"
)

// remote translates typed business ports into the deployed command protocol.
// An uncertain delivery is left for the caller to retry with the same identity.
type remote struct{ call wire.Call }

func (p remote) invoke(service string, c wire.Command, fields int) ([]string, string) {
	r := p.call(service, c)
	switch r.Code {
	case "offline", "lost":
		return nil, "deferred"
	case "ok":
		if fields == 0 {
			return nil, ""
		}
		row, exists := r.Rows[c.ID]
		if !exists {
			return nil, "corrupt"
		}
		f := strings.SplitN(row, ":", fields+1)
		if len(f) != fields {
			return nil, "corrupt"
		}
		return f, ""
	case "":
		return nil, "corrupt"
	default:
		return nil, r.Code
	}
}

func (p remote) Unit(id string) (string, string, string) {
	f, failure := p.invoke("charter", wire.Command{Op: "unit", ID: id}, 4)
	if failure != "" {
		return "", "", failure
	}
	return f[0], f[3], ""
}

func (p remote) SignReport(id, mandate, officer, unit string, count int) string {
	_, failure := p.invoke("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: officer, Key: "filing", Kind: "report", Amount: count}, 0)
	return failure
}

func (p remote) SignAudit(id, mandate, actor, unit string, views int) string {
	_, failure := p.invoke("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: actor, Key: "disclosure", Kind: "audit", Amount: views}, 0)
	return failure
}

func (p remote) Receive(id, sender string, serial, protocol int, payload string) string {
	_, failure := p.invoke("bureau", wire.Command{Op: "receive", ID: id, Ref: sender, Amount: serial, Version: protocol, SKU: payload}, 0)
	return failure
}

func (p remote) Status(id string) (string, string, string) {
	f, failure := p.invoke("bureau", wire.Command{Op: "status", ID: id}, 2)
	if failure != "" {
		return "", "", failure
	}
	return f[0], f[1], ""
}

func (p remote) Lookup(id string) (disclosure.Metadata, string) {
	f, failure := p.invoke("filing", wire.Command{Op: "filing", ID: id}, 8)
	if failure != "" {
		return disclosure.Metadata{}, failure
	}
	period, err := strconv.Atoi(f[1])
	protocol, errVersion := strconv.Atoi(f[5])
	if err != nil || errVersion != nil || (protocol != 1 && protocol != 2) {
		return disclosure.Metadata{}, "corrupt"
	}
	return disclosure.Metadata{Sender: f[0], Period: period, Status: f[4], Protocol: protocol}, ""
}

func (p remote) Payload(id string) (string, string) {
	f, failure := p.invoke("filing", wire.Command{Op: "payload", ID: id}, 1)
	if failure != "" {
		return "", failure
	}
	return f[0], ""
}

func numbers(fields []string, positions ...int) ([]int64, string) {
	values := make([]int64, len(positions))
	for i, pos := range positions {
		v, err := strconv.ParseInt(fields[pos], 10, 64)
		if err != nil {
			return nil, "corrupt"
		}
		values[i] = v
	}
	return values, ""
}

func (p remote) Payroll(key string) (filing.Run, string) {
	f, failure := p.invoke("payroll", wire.Command{Op: "summary", ID: key}, 8)
	if failure != "" {
		return filing.Run{}, failure
	}
	n, failure := numbers(f, 1, 5, 6)
	if failure != "" {
		return filing.Run{}, failure
	}
	return filing.Run{Company: f[0], Week: int(n[0]), Status: f[3], Gross: n[1], Withheld: n[2]}, ""
}

func (p remote) Customs(key string) (filing.Declaration, string) {
	f, failure := p.invoke("customs", wire.Command{Op: "declaration", ID: key}, 9)
	if failure != "" {
		return filing.Declaration{}, failure
	}
	n, failure := numbers(f, 5, 6, 8)
	if failure != "" {
		return filing.Declaration{}, failure
	}
	return filing.Declaration{Status: f[3], Duty: n[0], VAT: n[1], Penalty: n[2]}, ""
}

func (p remote) Control(key string) (filing.Register, string) {
	f, failure := p.invoke("control", wire.Command{Op: "register", ID: key}, 6)
	if failure != "" {
		return filing.Register{}, failure
	}
	n, failure := numbers(f, 0, 3, 4)
	if failure != "" {
		return filing.Register{}, failure
	}
	return filing.Register{Period: int(n[0]), Corrections: n[1], Gross: n[2], Status: f[5]}, ""
}

func (p remote) Factor(key string) (filing.Exposure, string) {
	f, failure := p.invoke("factor", wire.Command{Op: "exposure", ID: key}, 5)
	if failure != "" {
		return filing.Exposure{}, failure
	}
	n, failure := numbers(f, 0, 1, 2, 4)
	if failure != "" {
		return filing.Exposure{}, failure
	}
	return filing.Exposure{PrincipalDue: n[0], FeeDue: n[1], ObservedPaid: n[2], WrittenOff: n[3]}, ""
}
