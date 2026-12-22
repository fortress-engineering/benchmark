package border

import (
	"sort"

	"network/wire"
)

type declaration struct {
	Importer, Site, Origin, Status string
	Items                          []string
	Bond, Inspector                string
	Duty, VAT, Paid, Penalty       int
}

type item struct {
	Declaration, SKU, Status string
	Units, Value             int
	Assessment               assessment
	Released, Reserved       int
}

func (s *customsOffice) declare(c wire.Command) wire.Result {
	switch c.Op {
	case "manifest":
		if s.Declarations[c.ID] != nil {
			return result("duplicate")
		}
		account := s.Importers[c.Ref]
		if account == nil {
			return result("missing")
		}
		if account.Status != "licensed" {
			return result("conflict")
		}
		if account.Broker != c.Actor {
			return result("denied")
		}
		s.Declarations[c.ID] = &declaration{Importer: c.Ref, Site: c.Site, Origin: c.Kind, Status: "draft"}
	case "goods":
		if s.Items[c.ID] != nil {
			return result("duplicate")
		}
		d := s.Declarations[c.Ref]
		if d == nil {
			return result("missing")
		}
		if d.Status != "draft" {
			return result("conflict")
		}
		if c.Units < 1 || c.Units > 10000 || c.Amount < 1 || c.Amount > 1000000 {
			return result("invalid")
		}
		s.Items[c.ID] = &item{Declaration: c.Ref, SKU: c.SKU, Units: c.Units, Value: c.Amount, Status: "listed"}
		d.Items = append(d.Items, c.ID)
	case "remove":
		i := s.Items[c.ID]
		if i == nil {
			return result("missing")
		}
		if i.Status != "listed" || s.Declarations[i.Declaration].Status != "draft" {
			return result("conflict")
		}
		i.Status = "removed"
	case "file":
		return s.file(c.ID, c.Key)
	case "withdraw":
		d := s.Declarations[c.ID]
		if d == nil {
			return result("missing")
		}
		if d.Status != "draft" && d.Status != "filed" {
			return result("conflict")
		}
		if d.Status == "filed" {
			s.Bonds[d.Bond].Exposure -= d.Duty + d.VAT
		}
		for _, id := range d.Items {
			if i := s.Items[id]; i.Status != "removed" {
				i.Status = "cancelled"
			}
		}
		d.Status = "withdrawn"
	case "declaration":
		d := s.Declarations[c.ID]
		if d == nil {
			return result("missing")
		}
		return row(c.ID, "%s:%s:%s:%s:%s:%d:%d:%d:%d", d.Importer, d.Site, d.Origin, d.Status, identifier(d.Bond), d.Duty, d.VAT, d.Paid, d.Penalty)
	case "item":
		i := s.Items[c.ID]
		if i == nil {
			return result("missing")
		}
		a := i.Assessment
		if c.Version == 1 {
			return row(c.ID, "%s:%s:%d:%d:%s:%s:%d:%d", i.Declaration, i.SKU, i.Units, i.Value, i.Status, identifier(a.Schedule), a.Duty, a.VAT)
		}
		return row(c.ID, "%s:%s:%d:%d:%s:%s:%d:%d:%d:%d", i.Declaration, i.SKU, i.Units, i.Value, i.Status, identifier(a.Schedule), a.Duty, a.VAT, i.Released, i.Reserved)
	}
	return result("ok")
}

func (s *customsOffice) file(id, key string) wire.Result {
	d := s.Declarations[id]
	if d == nil {
		return result("missing")
	}
	if d.Status != "draft" || s.Importers[d.Importer].Status != "licensed" {
		return result("conflict")
	}
	b := s.Bonds[key]
	if b == nil {
		return result("missing")
	}
	if b.Importer != d.Importer {
		return result("mismatch")
	}
	if b.Expiry < s.Today {
		return result("expired")
	}

	// Assess the entire manifest before comparing the sum with the bond.
	sort.Strings(d.Items)
	count := 0
	for _, itemID := range d.Items {
		i := s.Items[itemID]
		if i.Status != "listed" {
			continue
		}
		a, code := s.quote(i.SKU, d.Origin, i.Value)
		if code != "ok" {
			return result(code)
		}
		i.Assessment = a
		i.Status = "bonded"
		d.Duty += a.Duty
		d.VAT += a.VAT
		count++
	}
	if count == 0 {
		return result("empty")
	}
	if d.Duty+d.VAT > b.Limit-b.Exposure {
		return result("limit")
	}
	b.Exposure += d.Duty + d.VAT
	d.Bond, d.Status = key, "filed"
	return result("ok")
}
