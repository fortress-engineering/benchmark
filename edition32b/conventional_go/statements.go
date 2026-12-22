package main

import (
	"strconv"

	"network/wire"
)

type statementLine struct {
	Ref, Status, Uploader, Resolver string
	Amount, Correction, Period      int
}

type amendment struct {
	Ref, Actor                            string
	OriginalPeriod, Amount, BookingPeriod int
}

type book struct {
	PostedGross, PostedTax int
	Cash, Reserved         int
	CumulativeAmendments   int
}

func (m *merchantState) importLine(c wire.Command) wire.Result {
	if m.Lines[c.ID] != nil {
		return result("duplicate")
	}
	t := m.Transfers[c.Ref]
	if t == nil {
		return result("missing")
	}
	if t.Status != "ready" && t.Status != "settled" {
		return result("conflict")
	}
	if c.Amount <= 0 {
		return result("invalid")
	}
	if t.StatementID != "" {
		return result("duplicate")
	}
	status := "open"
	if t.Status == "settled" && t.Amount == c.Amount {
		status = "matched"
	}
	m.Lines[c.ID] = &statementLine{Ref: c.Ref, Status: status, Uploader: c.Actor, Amount: c.Amount}
	t.StatementID = c.ID
	return result("ok")
}

func (m *merchantState) handleLine(c wire.Command) wire.Result {
	line := m.Lines[c.ID]
	if line == nil {
		return result("missing")
	}
	if c.Op == "line" {
		return row(c.ID, line.Ref, line.Amount, line.Status, line.Uploader, line.Resolver, line.Correction, line.Period)
	}
	if line.Status != "open" {
		return result("conflict")
	}
	if line.Uploader == c.Actor {
		return result("forbidden")
	}
	t := m.Transfers[line.Ref]
	if t.Status != "settled" {
		return result("waiting")
	}
	if c.Op == "match" {
		if line.Amount != t.Amount {
			return result("disputed")
		}
		line.Status = "matched"
	} else {
		if c.Amount != t.Amount || c.Amount == line.Amount {
			return result("invalid")
		}
		line.Status = "corrected"
		line.Correction, line.Period = c.Amount, m.Period
	}
	line.Resolver = c.Actor
	return result("ok")
}

func (m *merchantState) closePeriod(day int) wire.Result {
	if day != m.Period {
		return result("stale")
	}
	for _, line := range m.Lines {
		if line.Status == "open" {
			return result("disputed")
		}
	}
	for _, t := range m.Transfers {
		if t.Status == "settled" && t.StatementID == "" {
			return result("unmatched")
		}
	}
	m.Books[day] = book{
		PostedGross: m.PostedGross, PostedTax: m.PostedTax,
		Cash: m.Cash, Reserved: m.Reserved, CumulativeAmendments: m.AmendmentTotal,
	}
	m.Period++
	return result("ok")
}

func (m *merchantState) readBook(day, version int) wire.Result {
	b, ok := m.Books[day]
	if !ok {
		return result("missing")
	}
	fields := []any{b.PostedGross, b.PostedTax, b.Cash, b.Reserved}
	if version != 1 {
		fields = append(fields, b.CumulativeAmendments)
	}
	return row(strconv.Itoa(day), fields...)
}

func (m *merchantState) amend(c wire.Command) wire.Result {
	if _, exists := m.Amendments[c.ID]; exists {
		return result("duplicate")
	}
	if _, closed := m.Books[c.Day]; !closed {
		return result("missing")
	}
	t := m.Transfers[c.Ref]
	if t == nil {
		return result("missing")
	}
	if t.Posted != c.Day {
		return result("conflict")
	}
	if t.participant(c.Actor) {
		return result("forbidden")
	}
	delta := t.Adjustments + c.Amount
	if c.Amount == 0 || delta < -t.Amount || delta > t.Amount {
		return result("invalid")
	}
	m.Amendments[c.ID] = amendment{
		Ref: c.Ref, Actor: c.Actor, OriginalPeriod: c.Day, Amount: c.Amount, BookingPeriod: m.Period,
	}
	t.Adjustments = delta
	m.AmendmentTotal += c.Amount
	return result("ok")
}
