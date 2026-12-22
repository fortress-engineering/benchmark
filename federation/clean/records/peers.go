package records

import (
	"strconv"
	"strings"

	"network/group/records/internal/disclosure"
	"network/group/records/internal/filing/model"
	"network/wire"
)

type client struct{ call wire.Call }

func (p client) invoke(service string, command wire.Command) (string, string) {
	response := p.call(service, command)
	switch response.Code {
	case "ok":
		return response.Rows[command.ID], ""
	case "offline", "lost":
		return "", "deferred"
	case "":
		return "", "corrupt"
	default:
		return "", response.Code
	}
}

func (p client) projection(service, operation, id string, width int) ([]string, string) {
	data, err := p.invoke(service, wire.Command{Op: operation, ID: id})
	if err != "" {
		return nil, err
	}
	fields := strings.Split(data, ":")
	if len(fields) != width {
		return nil, "corrupt"
	}
	return fields, ""
}

type filingPeers struct{ client }

func (p filingPeers) Unit(id string) (string, string, string) {
	unit, err := p.projection("charter", "unit", id, 4)
	if err != "" {
		return "", "", err
	}
	return unit[0], unit[3], ""
}

func (p filingPeers) Sign(id, mandate, actor, unit string, count int) string {
	_, err := p.invoke("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Actor: actor, Site: unit, Key: "filing", Kind: "report", Amount: count})
	return err
}

func (p filingPeers) Receive(id, sender string, serial, protocol int, payload string) string {
	_, err := p.invoke("bureau", wire.Command{Op: "receive", ID: id, Ref: sender, Amount: serial, Version: protocol, SKU: payload})
	return err
}

func (p filingPeers) Status(id string) (string, string, string) {
	status, err := p.projection("bureau", "status", id, 2)
	if err != "" {
		return "", "", err
	}
	return status[0], status[1], ""
}

func (p filingPeers) Evidence(kind, key string) (model.Evidence, string) {
	var e model.Evidence
	var malformed bool
	number := func(field string) int64 {
		n, err := strconv.ParseInt(field, 10, 64)
		if err != nil {
			malformed = true
		}
		return n
	}
	switch kind {
	case "wages":
		fields, err := p.projection("payroll", "summary", key, 8)
		if err != "" {
			return e, err
		}
		e.Company, e.Period, e.Status = fields[0], int(number(fields[1])), fields[3]
		e.Gross, e.Withheld = number(fields[5]), number(fields[6])
	case "imports":
		fields, err := p.projection("customs", "declaration", key, 9)
		if err != "" {
			return e, err
		}
		e.Status = fields[3]
		e.Duty, e.VAT, e.Penalty = number(fields[5]), number(fields[6]), number(fields[8])
	case "clearing":
		fields, err := p.projection("control", "register", key, 6)
		if err != "" {
			return e, err
		}
		e.Period, e.Status = int(number(fields[0])), fields[5]
		e.Gross, e.Corrections = number(fields[4]), number(fields[3])
	case "credit":
		fields, err := p.projection("factor", "exposure", key, 5)
		if err != "" {
			return e, err
		}
		e.PrincipalDue, e.FeeDue = number(fields[0]), number(fields[1])
		e.ObservedPaid, e.WrittenOff = number(fields[2]), number(fields[4])
	default:
		return e, "invalid"
	}
	if malformed {
		return e, "corrupt"
	}
	return e, ""
}

type disclosurePeers struct{ client }

func (p disclosurePeers) UnitStatus(unit string) (string, string) {
	fields, err := p.projection("charter", "unit", unit, 4)
	if err != "" {
		return "", err
	}
	return fields[3], ""
}

func (p disclosurePeers) Filing(id string) (disclosure.Filing, string) {
	fields, err := p.projection("filing", "filing", id, 8)
	if err != "" {
		return disclosure.Filing{}, err
	}
	period, e1 := strconv.Atoi(fields[1])
	protocol, e2 := strconv.Atoi(fields[5])
	if e1 != nil || e2 != nil || (protocol != 1 && protocol != 2) {
		return disclosure.Filing{}, "corrupt"
	}
	return disclosure.Filing{Sender: fields[0], Status: fields[4], Period: period, Protocol: protocol}, ""
}

func (p disclosurePeers) Payload(id string) (string, string) {
	return p.invoke("filing", wire.Command{Op: "payload", ID: id})
}

func (p disclosurePeers) Sign(id, mandate, actor, unit string, views int) string {
	_, err := p.invoke("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Actor: actor, Site: unit, Key: "disclosure", Kind: "audit", Amount: views})
	return err
}
