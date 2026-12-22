package workforce

import (
	"fmt"

	"network/wire"
)

type remittance struct {
	Run, Identity, Status, Wire string
	Amount                      int64
}

func (p *payroll) reserve(c wire.Command) wire.Result {
	if p.Remittances[c.ID] != nil {
		return result("duplicate")
	}
	r := p.Runs[c.Ref]
	if r == nil {
		return result("missing")
	}
	if r.Status != "authorized" {
		return result("conflict")
	}
	s := r.Slips[c.Key]
	if s == nil {
		return result("missing")
	}
	if c.Amount < 1 || c.Amount > 1000000 {
		return result("invalid")
	}
	amount := int64(c.Amount)
	if amount > s.outstanding()-s.Reserved {
		return result("balance")
	}
	s.Reserved += amount
	p.Remittances[c.ID] = &remittance{Run: c.Ref, Identity: c.Key, Amount: amount, Status: "pending"}
	return result("ok")
}

func (p *payroll) remit(c wire.Command, call wire.Call) wire.Result {
	m := p.Remittances[c.ID]
	if m == nil {
		return result("missing")
	}
	if c.Op == "payment" {
		wireID := m.Wire
		if wireID == "" {
			wireID = "-"
		}
		return row(c.ID, "%s:%s:%d:%s:%s", m.Run, m.Identity, m.Amount, m.Status, wireID)
	}
	if m.Status != "pending" {
		return result("conflict")
	}
	s := p.Runs[m.Run].Slips[m.Identity]
	if c.Op == "cancel" {
		s.Reserved -= m.Amount
		m.Status = "cancelled"
		return result("ok")
	}
	for _, prior := range p.Remittances {
		if prior.Wire == c.Ref {
			return result("duplicate")
		}
	}
	reply := contact(call, "treasury", wire.Command{Op: "wire", ID: c.Ref})
	if reply.Code != "ok" {
		return reply
	}
	transfer := fields(reply, c.Ref, 8)
	if transfer[7] != "final" {
		return result("waiting")
	}
	if int64(number(transfer[1])) != m.Amount {
		return result("mismatch")
	}
	m.Status, m.Wire = "paid", c.Ref
	s.Reserved -= m.Amount
	s.Paid += m.Amount
	return result("ok")
}

func (p *payroll) liability(company string) wire.Result {
	values := map[string]string{}
	for id, r := range p.Runs {
		if r.Company != company || (r.Status != "authorized" && r.Status != "closed") {
			continue
		}
		t := r.totals()
		values[id] = fmt.Sprintf("%d:%d:%d:%d", r.Week, t.Gross-t.Withheld-t.Paid, t.Reserved, t.Withheld)
	}
	return rows(values)
}
