// Package journals owns preparation, independent review and the sealed journal register.
package journals

import (
	"network/accounting"
	"network/decision"
)

type Line struct {
	Account string
	Amount  int
	Status  string
}

type Journal struct {
	Center, Preparer, Status, Approver, Reason, Original string
	Period                                               int
	Lines                                                map[string]*Line
	Source                                               Source
}

type Register struct {
	Entries    map[string]*Journal
	LineOwners map[string]string
	Splits     map[string]map[string]int
}

func New() Register {
	return Register{Entries: map[string]*Journal{}, LineOwners: map[string]string{}, Splits: map[string]map[string]int{}}
}

func draft(center, actor, reason, original string, period int) *Journal {
	return &Journal{Center: center, Preparer: actor, Reason: reason, Original: original, Period: period, Status: "draft", Lines: map[string]*Line{}}
}

func (r Register) Begin(id, center, actor string, day, period int, centers accounting.Centers, grants accounting.Mandates) decision.Code {
	if r.Entries[id] != nil {
		return decision.Duplicate
	}
	if centers[center] == nil {
		return decision.Missing
	}
	if day != period {
		return "stale"
	}
	if !grants.Allows(actor, "prepare", period) {
		return decision.Forbidden
	}
	r.Entries[id] = draft(center, actor, "ordinary", "", period)
	return decision.OK
}

func (j *Journal) require(status string) decision.Code {
	if j == nil {
		return decision.Missing
	}
	if j.Status != status {
		return decision.Conflict
	}
	return decision.OK
}

func signed(amount int) bool {
	return amount != 0 && amount >= -accounting.MaxAmount && amount <= accounting.MaxAmount
}

const lineLimit = 32

func (r Register) addLine(id, ref, account string, amount int) {
	r.LineOwners[id] = ref
	r.Entries[ref].Lines[id] = &Line{Account: account, Amount: amount, Status: "active"}
}

func (r Register) Line(id, ref, account string, amount int, chart accounting.Chart) decision.Code {
	if _, ok := r.LineOwners[id]; ok {
		return decision.Duplicate
	}
	j := r.Entries[ref]
	if d := j.require("draft"); d != decision.OK {
		return d
	}
	if d := chart[account].Posting(); d != decision.OK {
		return d
	}
	if !signed(amount) {
		return decision.Invalid
	}
	if len(j.Lines) >= lineLimit {
		return "limit"
	}
	r.addLine(id, ref, account, amount)
	return decision.OK
}

func (r Register) Redact(id string) decision.Code {
	owner, ok := r.LineOwners[id]
	if !ok {
		return decision.Missing
	}
	j := r.Entries[owner]
	line := j.Lines[id]
	if j.Status != "draft" || line.Status != "active" {
		return decision.Conflict
	}
	line.Status = "removed"
	return decision.OK
}

func (j *Journal) Preview() map[string]int {
	totals := map[string]int{}
	for _, l := range j.Lines {
		if l.Status == "active" {
			totals[l.Account] += l.Amount
		}
	}
	return totals
}

func (j *Journal) Void(actor string) decision.Code {
	if j == nil {
		return decision.Missing
	}
	if j.Status != "draft" && j.Status != "submitted" {
		return decision.Conflict
	}
	if actor != j.Preparer {
		return decision.Forbidden
	}
	j.Status = "void"
	j.Source = Source{}
	return decision.OK
}

func (j *Journal) Submit(actor string, grants accounting.Mandates) decision.Code {
	if d := j.require("draft"); d != decision.OK {
		return d
	}
	if actor != j.Preparer || !grants.Allows(actor, "prepare", j.Period) {
		return decision.Forbidden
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
	return decision.OK
}

func (j *Journal) Approve(actor string, grants accounting.Mandates, centers accounting.Centers, chart accounting.Chart) decision.Code {
	if d := j.require("submitted"); d != decision.OK {
		return d
	}
	center := centers[j.Center]
	if !grants.Allows(actor, "approve", j.Period) || actor == j.Preparer || actor == center.Manager {
		return decision.Forbidden
	}
	expense := 0
	for id, amount := range j.Preview() {
		a := chart[id]
		if a.Frozen {
			return "frozen"
		}
		if a.Kind == "expense" {
			expense += amount
		}
	}
	if d := center.Book(j.Period, expense); d != decision.OK {
		return d
	}
	j.Approver, j.Status = actor, "posted"
	return decision.OK
}
