package ledger

import "network/application"

type Journal struct {
	Center, Preparer, Approver string
	Period                     int
	Status, Reason, Original   string
	Lines                      []string
	Source                     Source
}

type Line struct {
	Journal, Account string
	Amount           int
	Removed          bool
}

func (b *Books) Journal(id, center, actor string, day int) application.Status {
	if b.Journals[id] != nil {
		return application.Duplicate
	}
	if b.Centers[center] == nil {
		return application.Missing
	}
	if day != b.Period {
		return "stale"
	}
	if !b.authorized(actor, "prepare") {
		return application.Forbidden
	}
	b.Journals[id] = &Journal{Center: center, Preparer: actor, Period: day, Status: "draft", Reason: "ordinary"}
	return application.OK
}

const lineLimit = 32

func (b *Books) appendLine(id, journal, account string, amount int) {
	j := b.Journals[journal]
	j.Lines = append(j.Lines, id)
	b.Lines[id] = &Line{Journal: journal, Account: account, Amount: amount}
}

func (b *Books) Line(id, journal, account string, amount int) application.Status {
	if b.Lines[id] != nil {
		return application.Duplicate
	}
	j := b.Journals[journal]
	if j == nil {
		return application.Missing
	}
	if j.Status != "draft" {
		return application.Conflict
	}
	if s := b.posting(account); s != application.OK {
		return s
	}
	if !signed(amount) {
		return application.Invalid
	}
	if len(j.Lines) >= lineLimit {
		return "limit"
	}
	b.appendLine(id, journal, account, amount)
	return application.OK
}

func (b *Books) Redact(id string) application.Status {
	l := b.Lines[id]
	if l == nil {
		return application.Missing
	}
	if b.Journals[l.Journal].Status != "draft" || l.Removed {
		return application.Conflict
	}
	l.Removed = true
	return application.OK
}

func (b *Books) Preview(j *Journal) map[string]int {
	totals := make(map[string]int)
	for _, id := range j.Lines {
		if l := b.Lines[id]; !l.Removed {
			totals[l.Account] += l.Amount
		}
	}
	return totals
}

func (b *Books) Void(id, actor string) application.Status {
	j := b.Journals[id]
	if j == nil {
		return application.Missing
	}
	if j.Status != "draft" && j.Status != "submitted" {
		return application.Conflict
	}
	if j.Preparer != actor {
		return application.Forbidden
	}
	j.Status = "void"
	j.Source = Source{}
	return application.OK
}

func (b *Books) Submit(id, actor string) application.Status {
	j := b.Journals[id]
	if j == nil {
		return application.Missing
	}
	if j.Status != "draft" {
		return application.Conflict
	}
	if j.Preparer != actor || !b.authorized(actor, "prepare") {
		return application.Forbidden
	}
	total, represented := 0, 0
	for _, v := range b.Preview(j) {
		total += v
		if v != 0 {
			represented++
		}
	}
	if total != 0 {
		return "unbalanced"
	}
	if represented < 2 {
		return "empty"
	}
	j.Status = "submitted"
	return application.OK
}

func (b *Books) Approve(id, actor string) application.Status {
	j := b.Journals[id]
	if j == nil {
		return application.Missing
	}
	if j.Status != "submitted" {
		return application.Conflict
	}
	c := b.Centers[j.Center]
	if !b.authorized(actor, "approve") || actor == j.Preparer || actor == c.Manager {
		return application.Forbidden
	}
	spent := c.Spent
	for account, total := range b.Preview(j) {
		a := b.Accounts[account]
		if a.Frozen {
			return "frozen"
		}
		if a.Kind == "expense" {
			spent += total
		}
	}
	if spent > c.Limit {
		return "budget"
	}
	for _, line := range j.Lines {
		if l := b.Lines[line]; !l.Removed {
			b.book(l)
		}
	}
	c.Spent = spent
	j.Status, j.Approver = "posted", actor
	return application.OK
}
