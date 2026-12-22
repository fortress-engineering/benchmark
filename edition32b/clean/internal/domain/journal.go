package domain

import (
	"sort"
	"strconv"
)

type JournalLine struct {
	Account string
	Amount  int
	Status  string
}

type Journal struct {
	Center, Preparer, Approver, Reason, Original, Status string
	Period                                               int
	Lines                                                map[string]*JournalLine
	Source                                               Recognition
}

func NewJournal(center, actor string, period int) *Journal {
	return &Journal{Center: center, Preparer: actor, Period: period, Reason: "ordinary", Status: "draft", Lines: make(map[string]*JournalLine)}
}

func (j *Journal) AddLine(id, account string, amount int) Fault {
	if j.Status != "draft" {
		return Conflict
	}
	if !validLineAmount(amount) {
		return Invalid
	}
	if len(j.Lines) >= 32 {
		return "limit"
	}
	j.Lines[id] = &JournalLine{Account: account, Amount: amount, Status: "active"}
	return ""
}

func (j *Journal) Distribute(id string, shares map[string]int) Fault {
	if j.Status != "draft" {
		return Conflict
	}
	if len(j.Lines)+len(shares) > 32 {
		return "limit"
	}
	for account, n := range shares {
		j.Lines["D~"+id+"~"+account] = &JournalLine{Account: account, Amount: n, Status: "active"}
	}
	return ""
}

func (j *Journal) Redact(id string) Fault {
	if j.Status != "draft" || j.Lines[id].Status != "active" {
		return Conflict
	}
	j.Lines[id].Status = "removed"
	return ""
}

func (j *Journal) Preview() map[string]int {
	totals := make(map[string]int)
	for _, l := range j.Lines {
		if l.Status == "active" {
			totals[l.Account] += l.Amount
		}
	}
	return totals
}

func (j *Journal) Void(actor string) Fault {
	if j.Status != "draft" && j.Status != "submitted" {
		return Conflict
	}
	if actor != j.Preparer {
		return Forbidden
	}
	j.Status = "void"
	j.Source = Recognition{}
	return ""
}

func (j *Journal) Submit(actor string, m Mandates) Fault {
	if j.Status != "draft" {
		return Conflict
	}
	if actor != j.Preparer || !m.Allows(actor, "prepare", j.Period) {
		return Forbidden
	}
	sum, count := 0, 0
	for _, amount := range j.Preview() {
		sum += amount
		if amount != 0 {
			count++
		}
	}
	if sum != 0 {
		return "unbalanced"
	}
	if count < 2 {
		return "empty"
	}
	j.Status = "submitted"
	return ""
}

// Adjustments carry no source and never mutate an earlier journal.
func (j *Journal) Adjustment(id, ref, actor string, period int, reverse bool) *Journal {
	next := NewJournal(j.Center, actor, period)
	next.Reason, next.Original = "correction", ref
	if !reverse {
		return next
	}
	next.Reason, next.Status = "reversal", "submitted"
	var ids []string
	for key, l := range j.Lines {
		if l.Status == "active" {
			ids = append(ids, key)
		}
	}
	sort.Strings(ids)
	for i, key := range ids {
		old := j.Lines[key]
		name := "V~" + id + "~" + strconv.Itoa(i+1)
		next.Lines[name] = &JournalLine{Account: old.Account, Amount: -old.Amount, Status: "active"}
	}
	return next
}
