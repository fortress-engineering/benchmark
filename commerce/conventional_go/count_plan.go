package main

import (
	"fmt"
	"network/wire"
	"strconv"
	"strings"
)

type countLine struct {
	Site, Policy, Open string
	Due                int
}
type countPolicy struct {
	SKU                              string
	Tolerance, Cost, Interval, Basis int
}

func (b *countBook) due(site string) map[string]string {
	rows := map[string]string{}
	for id, l := range b.Lines {
		if age := b.Day - l.Due; age >= 0 && l.Site == site && l.Open == "" {
			p := b.Policies[l.Policy]
			rows[id] = fmt.Sprintf("%s:%d:%d:%d", p.SKU, l.Due, age, (age+1)*p.Cost)
		}
	}
	return rows
}
func (b *countBook) plan(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= b.Day || c.Day > 365000 {
			return result("stale")
		}
		b.Day = c.Day
	case "policy":
		if _, ok := b.Policies[c.ID]; ok {
			return result("duplicate")
		}
		if min(c.Units, c.Tax) < 0 || max(c.Units, c.Tax) > 10000 || c.Amount < 1 || c.Amount > 100000 || c.Day < 1 || c.Day > 365 {
			return result("invalid")
		}
		b.Policies[c.ID] = countPolicy{c.SKU, c.Units, c.Amount, c.Day, c.Tax}
	case "register":
		if b.Lines[c.ID] != nil {
			return result("duplicate")
		}
		p, ok := b.Policies[c.Ref]
		if !ok {
			return result("missing")
		}
		for _, l := range b.Lines {
			if l.Site == c.Site && b.Policies[l.Policy].SKU == p.SKU {
				return result("duplicate")
			}
		}
		b.Lines[c.ID] = &countLine{Site: c.Site, Policy: c.Ref, Due: b.Day}
	case "due":
		return wire.Result{Code: "ok", Rows: b.due(c.Site)}
	case "open":
		if b.Sheets[c.ID] != nil {
			return result("duplicate")
		}
		l := b.Lines[c.Ref]
		if l == nil {
			return result("missing")
		}
		if l.Open != "" {
			return result("busy")
		}
		sku := b.Policies[l.Policy].SKU
		r := contact(call, "warehouse", wire.Command{Op: "stock", Site: l.Site, SKU: sku})
		if r.Code != "ok" {
			return r
		}
		fields := strings.Split(r.Rows[sku], ":")
		if len(fields) != 6 {
			return result("invalid")
		}
		if fields[5] != "open" {
			return result("frozen")
		}
		before, e := strconv.Atoi(fields[0])
		held, f := strconv.Atoi(fields[1])
		if e != nil || f != nil {
			return result("invalid")
		}
		l.Open = c.ID
		b.Sheets[c.ID] = &countSheet{Line: c.Ref, Planner: c.Actor, Opened: b.Day, Before: before, Reserved: held, Status: "counting"}
	}
	return result("ok")
}
