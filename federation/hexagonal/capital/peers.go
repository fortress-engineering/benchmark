package capital

import (
	"network/group/capital/internal/factoring"
	"network/group/capital/internal/reconciliation"
	"network/wire"
)

func (p peers) Unit(id string) (string, bool, string) {
	fields, err := p.read("charter", "unit", id, 4)
	if err != "" {
		return "", false, err
	}
	return fields[0], fields[3] == "active", ""
}

func (p peers) Invoice(id string) (factoring.Invoice, string) {
	fields, err := p.read("sales", "receivable", id, 9)
	if err != "" {
		return factoring.Invoice{}, err
	}
	return factoring.Invoice{Buyer: fields[1], Base: number(fields[3]), Paid: number(fields[6]), Due: number(fields[4]), Open: fields[8] == "open"}, ""
}

func (p peers) Release(id, actor, mandate, unit string, principal int64) string {
	_, err := p.request("charter", wire.Command{Op: "sign", ID: id, Actor: actor, Ref: mandate, Site: unit, Key: "factor", Kind: "release", Amount: int(principal)})
	return err
}

func (p peers) Transfer(id string) (int64, bool, string) {
	fields, err := p.read("treasury", "wire", id, 8)
	if err != "" {
		return 0, false, err
	}
	return number(fields[1]), fields[7] == "final", ""
}

func (p peers) Settlement(id string) (reconciliation.Settlement, string) {
	fields, err := p.read("treasury", "wire", id, 8)
	if err != "" {
		return reconciliation.Settlement{}, err
	}
	return reconciliation.Settlement{Facility: fields[0], Principal: number(fields[1]), Maker: fields[4], Final: fields[7] == "final"}, ""
}

func (p peers) Payroll(id string) (reconciliation.Posting, string) {
	fields, err := p.read("payroll", "payment", id, 5)
	if err != "" {
		return reconciliation.Posting{}, err
	}
	return reconciliation.Posting{Wire: identifier(fields[4]), Amount: number(fields[2]), Paid: fields[3] == "paid"}, ""
}

func (p peers) Duty(id string) (reconciliation.Posting, string) {
	fields, err := p.read("customs", "payment", id, 4)
	if err != "" {
		return reconciliation.Posting{}, err
	}
	return reconciliation.Posting{Wire: identifier(fields[1]), Amount: number(fields[2])}, ""
}

func (p peers) Advance(id string) (reconciliation.Posting, string) {
	fields, err := p.read("factor", "loan", id, 13)
	if err != "" {
		return reconciliation.Posting{}, err
	}
	return reconciliation.Posting{Wire: identifier(fields[11]), Amount: number(fields[10])}, ""
}

func (p peers) Recourse(id string) (reconciliation.Posting, string) {
	fields, err := p.read("factor", "recovery", id, 7)
	if err != "" {
		return reconciliation.Posting{}, err
	}
	return reconciliation.Posting{Wire: identifier(fields[2]), Amount: number(fields[3])}, ""
}

func (p peers) Audit(id, actor, mandate, site string, statements int64) string {
	_, err := p.request("charter", wire.Command{Op: "sign", ID: id, Actor: actor, Ref: mandate, Site: site, Key: "control", Kind: "audit", Amount: int(statements)})
	return err
}
