package border

import "network/wire"

type payment struct {
	Declaration, Wire, Actor string
	Amount                   int
}

func (d *declaration) outstanding() int {
	return d.Duty + d.VAT + d.Penalty - d.Paid
}

func (s *customsOffice) clearance(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "payment":
		p, found := s.Payments[c.ID]
		if !found {
			return result("missing")
		}
		return row(c.ID, "%s:%s:%d:%s", p.Declaration, p.Wire, p.Amount, p.Actor)
	case "remit":
		return s.remit(c, call)
	}
	d := s.Declarations[c.ID]
	if d == nil {
		return result("missing")
	}
	account := s.Importers[d.Importer]
	switch c.Op {
	case "inspect":
		if d.Status != "filed" {
			return result("conflict")
		}
		if c.Actor == account.Broker {
			return result("separation")
		}
		switch c.Kind {
		case "clear":
			if c.Amount != 0 {
				return result("invalid")
			}
			d.Status = "examined"
		case "hold":
			if c.Amount < 1 || c.Amount > 1000000 {
				return result("invalid")
			}
			d.Status = "held"
		default:
			return result("invalid")
		}
		d.Inspector, d.Penalty = c.Actor, c.Amount
	case "appeal":
		if d.Status != "held" {
			return result("conflict")
		}
		if c.Actor != account.Broker {
			return result("denied")
		}
		d.Status = "appealed"
	case "decide":
		if d.Status != "appealed" {
			return result("conflict")
		}
		if c.Actor == account.Broker || c.Actor == d.Inspector {
			return result("separation")
		}
		if c.Amount < 0 || c.Amount > d.Penalty {
			return result("invalid")
		}
		d.Penalty, d.Status = c.Amount, "examined"
	case "concede":
		if d.Status != "held" {
			return result("conflict")
		}
		d.Status = "examined"
	case "authorize":
		if d.Status != "examined" {
			return result("conflict")
		}
		if d.outstanding() != 0 {
			return result("balance")
		}
		if c.Actor == account.Broker || c.Actor == d.Inspector {
			return result("separation")
		}
		var bonded []*item
		for _, id := range d.Items {
			if i := s.Items[id]; i.Status == "bonded" {
				bonded = append(bonded, i)
			}
		}
		r := peer(call, "charter", wire.Command{
			Op: "sign", ID: c.ID, Ref: c.Key, Site: account.Unit, Actor: c.Actor,
			Key: "customs", Kind: "inspect", Amount: len(bonded),
		})
		if r.Code != "ok" {
			return r
		}
		s.Bonds[d.Bond].Exposure -= d.Duty + d.VAT
		d.Status = "cleared"
		for _, i := range bonded {
			i.Status = "free"
		}
	}
	return result("ok")
}

func (s *customsOffice) remit(c wire.Command, call wire.Call) wire.Result {
	if _, exists := s.Payments[c.ID]; exists {
		return result("duplicate")
	}
	d := s.Declarations[c.Ref]
	if d == nil {
		return result("missing")
	}
	if d.Status != "examined" {
		return result("conflict")
	}
	if c.Amount < 1 || c.Amount > 1000000 || c.Amount > d.outstanding() {
		return result("invalid")
	}
	for _, p := range s.Payments {
		if p.Wire == c.Key {
			return result("duplicate")
		}
	}
	transfer, r := projection(call, "treasury", "wire", c.Key, 8)
	if r.Code != "ok" {
		return r
	}
	if transfer[7] != "final" {
		return result("waiting")
	}
	if number(transfer[1]) != c.Amount || transfer[4] != c.Actor {
		return result("mismatch")
	}
	s.Payments[c.ID] = payment{Declaration: c.Ref, Wire: c.Key, Actor: c.Actor, Amount: c.Amount}
	d.Paid += c.Amount
	return result("ok")
}
