package ledger

import (
	"sort"
	"strconv"

	"network/application"
)

func (b *Books) Adjust(id, original, actor string, reverse bool) application.Status {
	if b.Journals[id] != nil {
		return application.Duplicate
	}
	j := b.Journals[original]
	if j == nil {
		return application.Missing
	}
	if j.Status != "posted" || j.Reason != "ordinary" {
		return application.Conflict
	}
	if j.Period == b.Period {
		return "open"
	}
	if reverse {
		for _, other := range b.Journals {
			if other.Original == original && other.Reason == "reversal" && other.Status != "void" {
				return application.Duplicate
			}
		}
	}
	if !b.authorized(actor, "prepare") || actor == j.Approver {
		return application.Forbidden
	}
	adj := &Journal{Center: j.Center, Period: b.Period, Preparer: actor, Original: original, Status: "draft", Reason: "correction"}
	b.Journals[id] = adj
	if reverse {
		adj.Status, adj.Reason = "submitted", "reversal"
		ids := append([]string(nil), j.Lines...)
		sort.Strings(ids)
		for _, line := range ids {
			l := b.Lines[line]
			if !l.Removed {
				b.appendLine("V~"+id+"~"+strconv.Itoa(len(adj.Lines)+1), id, l.Account, -l.Amount)
			}
		}
	}
	return application.OK
}

func (b *Books) Chain(id string) (map[string]*Journal, application.Status) {
	j := b.Journals[id]
	if j == nil {
		return nil, application.Missing
	}
	if j.Reason != "ordinary" {
		return nil, application.Conflict
	}
	chain := make(map[string]*Journal)
	for key, v := range b.Journals {
		if v.Original == id && v.Status == "posted" {
			chain[key] = v
		}
	}
	return chain, application.OK
}
