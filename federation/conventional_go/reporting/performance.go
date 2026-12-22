package reporting

import (
	"sort"

	"network/wire"
)

type line struct {
	Agreement, Kind, Status                 string
	Price, Start, End, Allocation, Delivery int
}

// The agreement's state determines whether its remaining lines are planned,
// awaiting authorization, or performing. Removed and void lines are historical.
func (l *ledger) commitments(id string) map[string]*line {
	lines := make(map[string]*line)
	for key, p := range l.Lines {
		if p.Agreement == id && p.Status != "removed" && p.Status != "void" {
			lines[key] = p
		}
	}
	return lines
}

func (l *ledger) split(c wire.Command) wire.Result {
	if l.Lines[c.ID] != nil {
		return result("duplicate")
	}
	a := l.Agreements[c.Ref]
	if a == nil {
		return result("missing")
	}
	if a.Status != "draft" {
		return result("conflict")
	}
	if !positive(c.Amount) || c.Day <= l.Closed || c.Units < 1 || c.Units > 365 || c.Day+c.Units-1 > 365000 ||
		(c.Kind != "straight" && c.Kind != "point") {
		return result("invalid")
	}
	if len(l.commitments(c.Ref)) >= 32 {
		return result("limit")
	}
	l.Lines[c.ID] = &line{Agreement: c.Ref, Kind: c.Kind, Status: "planned", Price: c.Amount, Start: c.Day, End: c.Day + c.Units - 1}
	return result("ok")
}

func (l *ledger) performance(c wire.Command) wire.Result {
	p := l.Lines[c.ID]
	if p == nil {
		return result("missing")
	}
	switch c.Op {
	case "line":
		if c.Version == 1 {
			return row(c.ID, p.Agreement, p.Price, p.Start, p.End, p.Kind, p.Status, p.Allocation)
		}
		return row(c.ID, p.Agreement, p.Price, p.Start, p.End, p.Kind, p.Status, p.Allocation, p.Delivery)
	case "remove":
		if p.Status != "planned" || l.Agreements[p.Agreement].Status != "draft" {
			return result("conflict")
		}
		p.Status = "removed"
	case "deliver":
		if p.Status != "live" {
			return result("conflict")
		}
		if l.OpenCut != "" {
			return result("pending")
		}
		if p.Kind != "point" {
			return result("mismatch")
		}
		if c.Day < p.Start || c.Day > p.End || c.Day > l.Today || c.Day <= l.Closed {
			return result("invalid")
		}
		p.Delivery, p.Status = c.Day, "delivered"
	}
	return result("ok")
}

// Largest remainders receive the spare cents. Break ties by identifier so
// the allocation is independent of Go's map traversal order.
func allocate(lines map[string]*line, amount int) bool {
	type share struct {
		id               string
		cents, remainder int
	}
	total := 0
	for _, p := range lines {
		total += p.Price
	}
	shares := make([]share, 0, len(lines))
	left := amount
	for id, p := range lines {
		n := amount * p.Price
		shares = append(shares, share{id, n / total, n % total})
		left -= n / total
	}
	sort.Slice(shares, func(i, j int) bool {
		a, b := shares[i], shares[j]
		if a.remainder != b.remainder {
			return a.remainder > b.remainder
		}
		return a.id < b.id
	})
	for i := range shares {
		if i < left {
			shares[i].cents++
		}
		if shares[i].cents == 0 {
			return false
		}
	}
	for _, s := range shares {
		lines[s.id].Allocation = s.cents
	}
	return true
}

func (l *ledger) contract(c wire.Command, call wire.Call) wire.Result {
	a := l.Agreements[c.ID]
	if a == nil {
		return result("missing")
	}
	b := l.Books[a.Book]
	price := a.prices()
	switch c.Op {
	case "origin":
		return row(c.ID, a.Book, a.Kind, a.Key, a.Maker, price.Original, a.Status)
	case "position":
		total := 0
		for _, e := range l.Movements {
			if e.Status == "final" && l.Lines[e.Line].Agreement == c.ID {
				total += e.Delta
			}
		}
		return row(c.ID, price.Current, total, price.Current-total)
	case "cancel":
		if a.Status != "draft" {
			return result("conflict")
		}
		if c.Actor != a.Maker {
			return result("denied")
		}
		a.Status = "void"
		for _, p := range l.commitments(c.ID) {
			p.Status = "void"
		}
	case "submit":
		if a.Status != "draft" {
			return result("conflict")
		}
		lines := l.commitments(c.ID)
		if len(lines) == 0 {
			return result("empty")
		}
		if !allocate(lines, price.Original) {
			return result("small")
		}
		a.Status = "submitted"
		for _, p := range lines {
			p.Status = "awaiting"
		}
	case "authorize":
		if a.Status != "submitted" {
			return result("conflict")
		}
		if l.OpenCut != "" {
			return result("pending")
		}
		if c.Actor != b.Controller {
			return result("denied")
		}
		lines := l.commitments(c.ID)
		for _, p := range lines {
			if p.Start <= l.Closed {
				return result("closed")
			}
		}
		reply := contact(call, "charter", wire.Command{
			Op: "sign", ID: c.ID, Ref: c.Key, Site: b.Unit, Actor: c.Actor,
			Key: "recognition", Kind: "report", Amount: price.Original,
		})
		if reply.Code != "ok" {
			return reply
		}
		a.Status = "active"
		for _, p := range lines {
			p.Status = "live"
		}
	case "return":
		if a.Status != "submitted" {
			return result("conflict")
		}
		reply := contact(call, "charter", wire.Command{Op: "receipt", ID: c.ID, Key: "recognition"})
		if reply.Code == "ok" {
			return result("signed")
		}
		if reply.Code != "missing" {
			return reply
		}
		a.Status = "draft"
		for _, p := range l.commitments(c.ID) {
			p.Status, p.Allocation = "planned", 0
		}
	}
	return result("ok")
}
