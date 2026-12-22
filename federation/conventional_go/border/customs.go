package border

import (
	"encoding/json"
	"fmt"

	"network/wire"
)

type customsOffice struct {
	Today        int
	Importers    map[string]*importer
	Tariffs      map[string]tariff
	Bans         map[string]bool
	Bonds        map[string]*bond
	Declarations map[string]*declaration
	Items        map[string]*item
	Payments     map[string]payment
	Deliveries   map[string]*delivery
}

type importer struct{ Unit, Company, Broker, Status string }

type tariff struct {
	SKU, Origin              string
	DutyRate, VATRate, Start int
}

type bond struct {
	Importer                string
	Limit, Expiry, Exposure int
}

// Customs handles one command on the bonded inventory register.
func Customs(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var s customsOffice
	if previous == nil {
		s = customsOffice{
			Today: 1, Importers: make(map[string]*importer), Tariffs: make(map[string]tariff),
			Bans: make(map[string]bool), Bonds: make(map[string]*bond),
			Declarations: make(map[string]*declaration), Items: make(map[string]*item),
			Payments: make(map[string]payment), Deliveries: make(map[string]*delivery),
		}
	} else if json.Unmarshal(previous, &s) != nil || s.Today < 1 || s.Today > 365000 ||
		s.Importers == nil || s.Tariffs == nil || s.Bans == nil || s.Bonds == nil ||
		s.Declarations == nil || s.Items == nil || s.Payments == nil || s.Deliveries == nil {
		panic("invalid customs snapshot")
	}
	return finish(previous, &s, s.execute(c, call))
}

func (s *customsOffice) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today {
			return result("stale")
		}
		if c.Day > 365000 {
			return result("invalid")
		}
		s.Today = c.Day
	case "importer":
		if s.Importers[c.ID] != nil {
			return result("duplicate")
		}
		unit, r := projection(call, "charter", "unit", c.Ref, 4)
		if r.Code != "ok" {
			return r
		}
		if unit[3] != "active" {
			return result("conflict")
		}
		s.Importers[c.ID] = &importer{Unit: c.Ref, Company: unit[0], Broker: c.Actor, Status: "licensed"}
	case "suspend", "license", "identity":
		account := s.Importers[c.ID]
		if account == nil {
			return result("missing")
		}
		switch c.Op {
		case "identity":
			return row(c.ID, "%s:%s:%s:%s", account.Unit, account.Company, account.Broker, account.Status)
		case "suspend":
			if account.Status != "licensed" {
				return result("conflict")
			}
			account.Status = "suspended"
		case "license":
			if account.Status != "suspended" {
				return result("conflict")
			}
			account.Status = "licensed"
		}
	case "tariff":
		if _, exists := s.Tariffs[c.ID]; exists {
			return result("duplicate")
		}
		if c.Amount < 0 || c.Amount > 10000 || c.Tax < 0 || c.Tax > 10000 || c.Day < s.Today || c.Day > 365000 {
			return result("invalid")
		}
		for _, t := range s.Tariffs {
			if t.SKU == c.SKU && t.Origin == c.Kind && t.Start == c.Day {
				return result("duplicate")
			}
		}
		s.Tariffs[c.ID] = tariff{SKU: c.SKU, Origin: c.Kind, DutyRate: c.Amount, VATRate: c.Tax, Start: c.Day}
	case "ban", "lift":
		if s.Bans[c.ID] == (c.Op == "ban") {
			return result("conflict")
		}
		if c.Op == "ban" {
			s.Bans[c.ID] = true
		} else {
			delete(s.Bans, c.ID)
		}
	case "quote":
		a, code := s.quote(c.SKU, c.Kind, c.Amount)
		if code != "ok" {
			return result(code)
		}
		return row(c.ID, "%s:%d:%d:%d", a.Schedule, a.Duty, a.VAT, a.Duty+a.VAT)
	case "bond":
		if s.Bonds[c.ID] != nil {
			return result("duplicate")
		}
		account := s.Importers[c.Ref]
		if account == nil {
			return result("missing")
		}
		if account.Status != "licensed" {
			return result("conflict")
		}
		if c.Amount < 1 || c.Amount > 1000000 || c.Day < s.Today || c.Day > 365000 {
			return result("invalid")
		}
		s.Bonds[c.ID] = &bond{Importer: c.Ref, Limit: c.Amount, Expiry: c.Day}
	case "coverage":
		b := s.Bonds[c.ID]
		if b == nil {
			return result("missing")
		}
		return row(c.ID, "%s:%d:%d:%d", b.Importer, b.Limit, b.Expiry, b.Exposure)
	case "manifest", "goods", "remove", "file", "withdraw", "declaration", "item":
		return s.declare(c)
	case "inspect", "appeal", "decide", "concede", "remit", "authorize", "payment":
		return s.clearance(c, call)
	case "permit", "retract", "consign", "unload", "finish", "delivery":
		return s.release(c, call)
	case "summary":
		return s.summary(c.ID)
	default:
		return result("unknown")
	}
	return result("ok")
}

type assessment struct {
	Schedule  string
	Duty, VAT int
}

func (s *customsOffice) quote(sku, origin string, value int) (assessment, string) {
	if s.Bans[origin] {
		return assessment{}, "embargo"
	}
	if value < 1 || value > 1000000 {
		return assessment{}, "invalid"
	}
	var schedule string
	var current tariff
	for id, t := range s.Tariffs {
		if t.SKU == sku && t.Origin == origin && t.Start <= s.Today && t.Start > current.Start {
			schedule, current = id, t
		}
	}
	if schedule == "" {
		return assessment{}, "missing"
	}
	duty := (value*current.DutyRate + 5000) / 10000
	vat := ((value+duty)*current.VATRate + 5000) / 10000
	return assessment{Schedule: schedule, Duty: duty, VAT: vat}, "ok"
}

func (s *customsOffice) summary(id string) wire.Result {
	if s.Importers[id] == nil {
		return result("missing")
	}
	type totals struct{ duty, vat, penalty, paid, released int }
	sites := make(map[string]totals)
	for _, d := range s.Declarations {
		if d.Importer != id || d.Status == "withdrawn" {
			continue
		}
		t := sites[d.Site]
		t.duty += d.Duty
		t.vat += d.VAT
		t.penalty += d.Penalty
		t.paid += d.Paid
		for _, itemID := range d.Items {
			t.released += s.Items[itemID].Released
		}
		sites[d.Site] = t
	}
	rows := make(map[string]string)
	for site, t := range sites {
		rows[site] = fmt.Sprintf("%d:%d:%d:%d:%d:%d", t.duty, t.vat, t.penalty, t.paid, t.duty+t.vat+t.penalty-t.paid, t.released)
	}
	return wire.Result{Code: "ok", Rows: rows}
}
