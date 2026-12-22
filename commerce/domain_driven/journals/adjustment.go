package journals

import (
	"network/accounting"
	"network/decision"
	"sort"
	"strconv"
)

func (r Register) Adjust(id, ref, actor, reason string, period int, grants accounting.Mandates) decision.Code {
	if r.Entries[id] != nil {
		return decision.Duplicate
	}
	original := r.Entries[ref]
	if d := original.require("posted"); d != decision.OK {
		return d
	}
	if original.Reason != "ordinary" {
		return decision.Conflict
	}
	if original.Period == period {
		return "open"
	}
	if reason == "reversal" {
		for _, j := range r.Entries {
			if j.Original == ref && j.Reason == "reversal" && j.Status != "void" {
				return decision.Duplicate
			}
		}
	}
	if !grants.Allows(actor, "prepare", period) || actor == original.Approver {
		return decision.Forbidden
	}
	j := draft(original.Center, actor, reason, ref, period)
	r.Entries[id] = j
	if reason == "reversal" {
		var ids []string
		for key, line := range original.Lines {
			if line.Status == "active" {
				ids = append(ids, key)
			}
		}
		sort.Strings(ids)
		for i, key := range ids {
			l := original.Lines[key]
			r.addLine("V~"+id+"~"+strconv.Itoa(i+1), id, l.Account, -l.Amount)
		}
		j.Status = "submitted"
	}
	return decision.OK
}

func (r Register) Chain(id string) (map[string]*Journal, decision.Code) {
	if r.Entries[id] == nil {
		return nil, decision.Missing
	}
	if r.Entries[id].Reason != "ordinary" {
		return nil, decision.Conflict
	}
	posted := map[string]*Journal{}
	for key, j := range r.Entries {
		if j.Original == id && j.Status == "posted" {
			posted[key] = j
		}
	}
	return posted, decision.OK
}
