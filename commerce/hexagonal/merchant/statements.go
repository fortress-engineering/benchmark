package merchant

import "network/application"

type Line struct {
	Ref                        string
	Amount                     int
	Status, Uploader, Resolver string
	Correction, Period         int
}

func (m *Register) Upload(id, ref string, amount int, actor string) application.Status {
	if m.Lines[id] != nil {
		return application.Duplicate
	}
	t := m.Transfers[ref]
	if t == nil {
		return application.Missing
	}
	if t.Status != "ready" && t.Status != "settled" {
		return application.Conflict
	}
	if amount <= 0 {
		return application.Invalid
	}
	if _, ok := m.Statements[ref]; ok {
		return application.Duplicate
	}
	status := "open"
	if t.Status == "settled" && t.Amount == amount {
		status = "matched"
	}
	m.Lines[id] = &Line{Ref: ref, Amount: amount, Status: status, Uploader: actor}
	m.Statements[ref] = id
	return application.OK
}

func (m *Register) Match(id, actor string) application.Status {
	return m.resolve(id, actor, nil)
}
func (m *Register) Correct(id string, amount int, actor string) application.Status {
	return m.resolve(id, actor, &amount)
}

func (m *Register) resolve(id, actor string, correction *int) application.Status {
	line := m.Lines[id]
	if line == nil {
		return application.Missing
	}
	if line.Status != "open" {
		return application.Conflict
	}
	if line.Uploader == actor {
		return application.Forbidden
	}
	t := m.Transfers[line.Ref]
	if t.Status != "settled" {
		return application.Waiting
	}
	if correction == nil {
		if line.Amount != t.Amount {
			return application.Disputed
		}
		line.Status = "matched"
	} else {
		if *correction != t.Amount || *correction == line.Amount {
			return application.Invalid
		}
		line.Status, line.Correction, line.Period = "corrected", *correction, m.Period
	}
	line.Resolver = actor
	return application.OK
}
