package reporting

import (
	"strconv"
	"strings"

	"network/wire"
)

type entry struct {
	Member, Agreement, Line              string
	Delta, Converted, Owned              int
	Status, Source, Counterparty, Signer string
}

// Both exchange and ownership are rounded on the absolute amount. Keep
// the two steps separate because a fractional converted cent cannot carry.
func scale(amount, rate int) int {
	if amount < 0 {
		return -((-amount*rate + 5000) / 10000)
	}
	return (amount*rate + 5000) / 10000
}

func (p *pack) gather(call wire.Call) wire.Result {
	if p.Status != "collecting" {
		return result("conflict")
	}
	members := make(map[string]string)
	for id, m := range p.Perimeter {
		if m.Rate == 0 {
			return result("rate")
		}
		members[m.Book] = id
	}
	reply := contact(call, "recognition", wire.Command{Op: "roll", ID: p.Cut})
	if reply.Code != "ok" {
		return reply
	}
	imports := make(map[string]*entry)
	for id, record := range reply.Rows {
		values := strings.Split(record, ":")
		if len(values) != 4 {
			return result("invalid")
		}
		memberID, covered := members[values[0]]
		if !covered {
			continue
		}
		delta, err := strconv.Atoi(values[3])
		if err != nil || delta < -1_000_000 || delta > 1_000_000 {
			return result("invalid")
		}
		m := p.Perimeter[memberID]
		converted := scale(delta, m.Rate)
		imports[id] = &entry{
			Member: memberID, Agreement: values[1], Line: values[2], Status: "pending",
			Delta: delta, Converted: converted, Owned: scale(converted, m.Share),
		}
	}
	p.Imports = imports
	p.Status = "gathered"
	return result("ok")
}

func (p *pack) matching(c wire.Command, officer string, call wire.Call) wire.Result {
	if c.Op != "pair" && p.Status != "gathered" {
		return result("conflict")
	}
	e := p.Imports[c.Ref]
	if e == nil {
		return result("missing")
	}
	switch c.Op {
	case "pair":
		return row(c.Ref, e.Status, e.Source, e.Counterparty, e.Signer)
	case "classify":
		if e.Status != "pending" {
			return result("duplicate")
		}
		origin, reply := lookup(call, "recognition", "origin", e.Agreement)
		if reply.Code != "ok" {
			return reply
		}
		if len(origin) != 6 {
			return result("invalid")
		}
		e.Source = origin[2]
		e.Status = "external"
		if origin[1] == "transfer" {
			e.Status = "internal"
		}
	case "match":
		if e.Status != "internal" {
			return result("conflict")
		}
		counterparty := p.Perimeter[c.Key]
		if counterparty == nil {
			return result("missing")
		}
		if counterparty.Company == p.Perimeter[e.Member].Company {
			return result("domestic")
		}
		if c.Actor == p.Preparer || c.Actor == officer {
			return result("separation")
		}
		if c.Amount != e.Converted {
			return result("mismatch")
		}
		e.Status, e.Counterparty, e.Signer = "matched", c.Key, c.Actor
	case "contest":
		if e.Status != "matched" {
			return result("conflict")
		}
		e.Status = "disputed"
	case "resolve":
		if e.Status != "disputed" {
			return result("conflict")
		}
		if c.Actor != officer {
			return result("denied")
		}
		e.Status = "matched"
	}
	return result("ok")
}

type totals struct{ Exposure, Attributable, Eliminated int }

func (t totals) reported() int { return t.Attributable - t.Eliminated }

func (p *pack) submit() wire.Result {
	if p.Status != "gathered" {
		return result("conflict")
	}
	companies := make(map[string]totals)
	for _, m := range p.Perimeter {
		companies[m.Company] = totals{}
	}
	for _, e := range p.Imports {
		if e.Status != "external" && e.Status != "matched" {
			return result("incomplete")
		}
		company := p.Perimeter[e.Member].Company
		t := companies[company]
		t.Exposure += e.Converted
		t.Attributable += e.Owned
		if e.Status == "matched" {
			t.Eliminated += e.Owned
		}
		companies[company] = t
	}
	p.Totals = companies
	p.Status = "submitted"
	return result("ok")
}

func (p *pack) report() wire.Result {
	if p.Status != "submitted" && p.Status != "signed" && p.Status != "released" {
		return result("conflict")
	}
	records := make(map[string]string)
	for company, t := range p.Totals {
		records[company] = fields(t.Exposure, t.Attributable, t.Eliminated, t.reported())
	}
	return rows(records)
}
