package main

import (
	"strconv"
	"strings"

	"network/wire"
)

type servicePolicy struct {
	SKU                                string
	Limit, MaxClaims, Term, Deductible int
	Retired                            bool
}

type device struct {
	Order, Policy, Owner, Status     string
	Start, Expiry, Claims, Remaining int
	OpenTicket                       string
}

func (s *serviceState) policy(c wire.Command) wire.Result {
	p := s.Policies[c.ID]
	if c.Op == "retire" {
		if p == nil {
			return result("missing")
		}
		if p.Retired {
			return result("conflict")
		}
		p.Retired = true
		return result("ok")
	}
	if p != nil {
		return result("duplicate")
	}
	if c.Amount < 1 || c.Amount > 1_000_000 || c.Units < 1 || c.Units > 1_000_000 ||
		c.Day < 1 || c.Day > 3650 || c.Tax < 0 || c.Tax >= c.Amount {
		return result("invalid")
	}
	s.Policies[c.ID] = &servicePolicy{SKU: c.SKU, Limit: c.Amount, MaxClaims: c.Units, Term: c.Day, Deductible: c.Tax}
	return result("ok")
}

// Retired devices still occupy their original order slots. A zero margin
// permits a repair but gives no room for a further enrollment.
func (s *serviceState) availableSlots(orderID, sku string, call wire.Call) (int, string) {
	r := contact(call, "merchant", wire.Command{Op: "entitlement", ID: orderID})
	if r.Code != "ok" {
		return 0, r.Code
	}
	fields := strings.Split(r.Rows[orderID], ":")
	if len(fields) != 5 {
		return 0, "disputed"
	}
	if fields[0] != sku {
		return 0, "mismatch"
	}
	slots, err := strconv.Atoi(fields[2])
	if err != nil || slots < 0 {
		return 0, "disputed"
	}
	for _, d := range s.Devices {
		if d.Order == orderID {
			slots--
		}
	}
	return slots, "ok"
}

func (s *serviceState) enroll(c wire.Command, call wire.Call) wire.Result {
	if s.Devices[c.ID] != nil {
		return result("duplicate")
	}
	p := s.Policies[c.Key]
	if p == nil {
		return result("missing")
	}
	if p.Retired {
		return result("conflict")
	}
	slots, code := s.availableSlots(c.Ref, p.SKU, call)
	if code != "ok" {
		return result(code)
	}
	if slots <= 0 {
		return result("shortage")
	}
	s.Devices[c.ID] = &device{Order: c.Ref, Policy: c.Key, Owner: c.Actor, Start: s.Today,
		Expiry: s.Today + p.Term, Status: "active", Remaining: p.Limit}
	return result("ok")
}

func (s *serviceState) handleDevice(c wire.Command) wire.Result {
	d := s.Devices[c.ID]
	if d == nil {
		return result("missing")
	}
	if c.Op == "device" {
		return row(c.ID, d.Order, d.Policy, d.Owner, d.Start, d.Expiry, d.Status, d.Claims, d.Remaining, d.OpenTicket)
	}
	if d.Status != "active" {
		return result("conflict")
	}
	if d.Owner != c.Actor {
		return result("forbidden")
	}
	if c.Op == "transfer" && c.Ref == d.Owner {
		return result("invalid")
	}
	if d.OpenTicket != "" {
		return result("busy")
	}
	if c.Op == "transfer" {
		d.Owner = c.Ref
	} else {
		d.Status = "retired"
	}
	return result("ok")
}

type bulletin struct {
	SKU, Site, Status string
	End               int
	Applied           map[string]bool
}

func (s *serviceState) bulletin(c wire.Command) wire.Result {
	b := s.Recalls[c.ID]
	if c.Op == "recall" {
		if b != nil {
			return result("duplicate")
		}
		if c.Day < s.Today || c.Day > lastServiceDay {
			return result("invalid")
		}
		s.Recalls[c.ID] = &bulletin{SKU: c.SKU, Site: c.Site, End: c.Day, Status: "active", Applied: make(map[string]bool)}
		return result("ok")
	}
	if b == nil {
		return result("missing")
	}
	if c.Op == "bulletin" {
		return row(c.ID, b.SKU, b.Site, b.End, b.Status, len(b.Applied))
	}
	if b.Status != "active" {
		return result("conflict")
	}
	b.Status = "lifted"
	return result("ok")
}

func (s *serviceState) checkRecall(id, serial, sku, site string) string {
	b := s.Recalls[id]
	if b == nil {
		return "missing"
	}
	if b.Status != "active" || b.End < s.Today {
		return "expired"
	}
	if b.SKU != sku || b.Site != site {
		return "mismatch"
	}
	if b.Applied[serial] {
		return "duplicate"
	}
	return "ok"
}
