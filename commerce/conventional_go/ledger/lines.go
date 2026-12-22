package ledger

import "network/wire"

const maxLines = 32

type line struct {
	Journal, Account string
	Amount           int
	Status           string
}

func validSigned(amount int) bool {
	return amount != 0 && amount >= -maxAmount && amount <= maxAmount
}

func (b *books) appendLine(id, journalID, accountID string, amount int) {
	j := b.Journals[journalID]
	j.Lines = append(j.Lines, id)
	b.Lines[id] = &line{Journal: journalID, Account: accountID, Amount: amount, Status: "active"}
}

func (b *books) addLine(c wire.Command) wire.Result {
	if b.Lines[c.ID] != nil {
		return result("duplicate")
	}
	j := b.Journals[c.Ref]
	if j == nil {
		return result("missing")
	}
	if j.Status != "draft" {
		return result("conflict")
	}
	if code := b.checkPosting(c.Key); code != "" {
		return result(code)
	}
	if !validSigned(c.Amount) {
		return result("invalid")
	}
	if len(j.Lines) >= maxLines {
		return result("limit")
	}
	b.appendLine(c.ID, c.Ref, c.Key, c.Amount)
	return result("ok")
}

func (b *books) line(c wire.Command) wire.Result {
	l := b.Lines[c.ID]
	if l == nil {
		return result("missing")
	}
	if c.Op == "detail" {
		return row(c.ID, l.Journal, l.Account, l.Amount, l.Status)
	}
	if b.Journals[l.Journal].Status != "draft" || l.Status != "active" {
		return result("conflict")
	}
	l.Status = "removed"
	return result("ok")
}

func (b *books) preview(j *journal) map[string]int {
	totals := make(map[string]int)
	for _, id := range j.Lines {
		l := b.Lines[id]
		if l.Status == "active" {
			totals[l.Account] += l.Amount
		}
	}
	return totals
}
