package ledger

import (
	"fmt"
	"network/wire"
	"sort"
	"strconv"
)

func (b *books) adjust(c wire.Command) wire.Result {
	if b.Journals[c.ID] != nil {
		return result("duplicate")
	}
	original := b.Journals[c.Ref]
	if original == nil {
		return result("missing")
	}
	if original.Status != "posted" || original.Reason != "ordinary" {
		return result("conflict")
	}
	if original.Period == b.Period {
		return result("open")
	}
	if c.Op == "reverse" {
		for _, j := range b.Journals {
			if j.Original == c.Ref && j.Reason == "reversal" && j.Status != "void" {
				return result("duplicate")
			}
		}
	}
	if !b.authorized(c.Actor, "prepare") || c.Actor == original.Approver {
		return result("forbidden")
	}
	j := &journal{Center: original.Center, Preparer: c.Actor, Period: b.Period, Original: c.Ref, Reason: "correction", Status: "draft"}
	b.Journals[c.ID] = j
	if c.Op == "reverse" {
		j.Reason, j.Status = "reversal", "submitted"
		ids := append([]string(nil), original.Lines...)
		sort.Strings(ids)
		for _, id := range ids {
			l := b.Lines[id]
			if l.Status == "active" {
				newID := "V~" + c.ID + "~" + strconv.Itoa(len(j.Lines)+1)
				b.appendLine(newID, c.ID, l.Account, -l.Amount)
			}
		}
	}
	return result("ok")
}

func (b *books) chain(original string) wire.Result {
	rows := make(map[string]string)
	for id, j := range b.Journals {
		if j.Original == original && j.Status == "posted" {
			rows[id] = fmt.Sprintf("%s:%d:%s", j.Reason, j.Period, j.Approver)
		}
	}
	return wire.Result{Code: "ok", Rows: rows}
}
