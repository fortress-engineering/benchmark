package capital

import (
	"network/group/capital/internal/control"
	"network/wire"
)

type controlPeers struct{ gateway }

func (p controlPeers) Settlement(id string) (control.Settlement, string) {
	f, fail := p.read("treasury", "wire", id, 8)
	if fail != "" {
		return control.Settlement{}, fail
	}
	return control.Settlement{Facility: f[0], Principal: number(f[1]), Maker: f[4], Status: f[7]}, ""
}

func (p controlPeers) Payroll(key string) (control.Receipt, string) {
	f, fail := p.read("payroll", "payment", key, 5)
	if fail != "" {
		return control.Receipt{}, fail
	}
	return control.Receipt{Amount: number(f[2]), Status: f[3], Wire: f[4]}, ""
}

func (p controlPeers) Duty(key string) (control.Receipt, string) {
	f, fail := p.read("customs", "payment", key, 4)
	if fail != "" {
		return control.Receipt{}, fail
	}
	return control.Receipt{Wire: f[1], Amount: number(f[2])}, ""
}

func (p controlPeers) AdvancePayment(key string) (control.Receipt, string) {
	f, fail := p.read("factor", "loan", key, 13)
	if fail != "" {
		return control.Receipt{}, fail
	}
	return control.Receipt{Wire: optionalWire(f[11]), Amount: number(f[10])}, ""
}

func (p controlPeers) Recourse(key string) (control.Receipt, string) {
	f, fail := p.read("factor", "recovery", key, 7)
	if fail != "" {
		return control.Receipt{}, fail
	}
	return control.Receipt{Wire: optionalWire(f[2]), Amount: number(f[3])}, ""
}

func optionalWire(id string) string {
	if id == "-" {
		return ""
	}
	return id
}

func (p controlPeers) SignAudit(id, actor, mandate, site string, count int) string {
	_, fail := p.send("charter", wire.Command{Op: "sign", ID: id, Actor: actor, Ref: mandate, Site: site, Key: "control", Kind: "audit", Amount: count})
	return fail
}
