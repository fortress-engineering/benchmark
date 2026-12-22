package capital

import (
	"network/group/capital/internal/factor"
	"network/group/capital/internal/lending"
	"network/wire"
)

type factorPeers struct{ gateway }

func (p factorPeers) Unit(id string) (factor.Unit, string) {
	f, fail := p.read("charter", "unit", id, 4)
	if fail != "" {
		return factor.Unit{}, fail
	}
	return factor.Unit{Company: f[0], Status: f[3]}, ""
}

func (p factorPeers) Receivable(id string) (lending.Invoice, string) {
	f, fail := p.read("sales", "receivable", id, 9)
	if fail != "" {
		return lending.Invoice{}, fail
	}
	return lending.Invoice{Buyer: f[1], Base: number(f[3]), Due: int(number(f[4])), Paid: number(f[6]), Status: f[8]}, ""
}

func (p factorPeers) Transfer(id string) (factor.Transfer, string) {
	f, fail := p.read("treasury", "wire", id, 8)
	if fail != "" {
		return factor.Transfer{}, fail
	}
	return factor.Transfer{Principal: number(f[1]), Status: f[7]}, ""
}

func (p factorPeers) SignRelease(id, actor, mandate, unit string, amount int64) string {
	_, fail := p.send("charter", wire.Command{Op: "sign", ID: id, Actor: actor, Ref: mandate, Site: unit, Key: "factor", Kind: "release", Amount: int(amount)})
	return fail
}
