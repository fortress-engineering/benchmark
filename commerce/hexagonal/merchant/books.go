package merchant

import "network/application"

type Statement struct {
	PostedGross, PostedTax, Cash, Reserved, Delta int
}
type Amendment struct {
	Ref                    string
	OriginalPeriod, Amount int
	Actor                  string
	BookingPeriod          int
}

func (m *Register) Close(day int) application.Status {
	if day != m.Period {
		return "stale"
	}
	for _, line := range m.Lines {
		if line.Status == "open" {
			return application.Disputed
		}
	}
	for id, t := range m.Transfers {
		if _, exists := m.Statements[id]; t.Status == "settled" && !exists {
			return "unmatched"
		}
	}
	m.Books[day] = Statement{
		PostedGross: m.PostedGross, PostedTax: m.PostedTax,
		Cash: m.Cash, Reserved: m.Reserved, Delta: m.Delta,
	}
	m.Period++
	return application.OK
}

func (m *Register) Amend(id, ref string, day, amount int, actor string) application.Status {
	if _, exists := m.Amendments[id]; exists {
		return application.Duplicate
	}
	if _, exists := m.Books[day]; !exists {
		return application.Missing
	}
	t := m.Transfers[ref]
	if t == nil {
		return application.Missing
	}
	if t.Posted != day {
		return application.Conflict
	}
	if t.participant(actor) {
		return application.Forbidden
	}
	delta := m.Adjustments[ref] + amount
	if amount == 0 || delta < -t.Amount || delta > t.Amount {
		return application.Invalid
	}
	m.Amendments[id] = Amendment{Ref: ref, OriginalPeriod: day, Amount: amount, Actor: actor, BookingPeriod: m.Period}
	m.Adjustments[ref] = delta
	m.Delta += amount
	return application.OK
}
