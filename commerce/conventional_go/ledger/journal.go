package ledger

import "network/wire"

type journal struct {
	Center, Preparer, Approver string
	Period                     int
	Status, Reason, Original   string
	Lines                      []string
	Source                     recognition
}

func (b *books) start(c wire.Command) wire.Result {
	if b.Journals[c.ID] != nil {
		return result("duplicate")
	}
	if b.Centers[c.Ref] == nil {
		return result("missing")
	}
	if c.Day != b.Period {
		return result("stale")
	}
	if !b.authorized(c.Actor, "prepare") {
		return result("forbidden")
	}
	b.Journals[c.ID] = &journal{Center: c.Ref, Preparer: c.Actor, Period: b.Period, Status: "draft", Reason: "ordinary"}
	return result("ok")
}

func (b *books) onJournal(c wire.Command, call wire.Call) wire.Result {
	j := b.Journals[c.ID]
	if j == nil {
		return result("missing")
	}
	switch c.Op {
	case "preview":
		return amounts(b.preview(j))
	case "status":
		if c.Version == 1 {
			return row(c.ID, j.Center, j.Period, j.Preparer, j.Status, j.Approver)
		}
		return row(c.ID, j.Center, j.Period, j.Preparer, j.Status, j.Approver, j.Reason, j.Original)
	case "void":
		if j.Status != "draft" && j.Status != "submitted" {
			return result("conflict")
		}
		if j.Preparer != c.Actor {
			return result("forbidden")
		}
		j.Status = "void"
		j.Source = recognition{}
		return result("ok")
	case "submit":
		return b.submit(j, c.Actor)
	case "approve":
		return b.approve(j, c.Actor)
	case "attach":
		return b.attach(j, c, call)
	case "source":
		return j.Source.row(c.ID)
	case "chain":
		if j.Reason != "ordinary" {
			return result("conflict")
		}
		return b.chain(c.ID)
	default:
		return result("unknown")
	}
}

func (b *books) submit(j *journal, actor string) wire.Result {
	if j.Status != "draft" {
		return result("conflict")
	}
	if j.Preparer != actor || !b.authorized(actor, "prepare") {
		return result("forbidden")
	}
	sum, nonzero := 0, 0
	for _, value := range b.preview(j) {
		sum += value
		if value != 0 {
			nonzero++
		}
	}
	if sum != 0 {
		return result("unbalanced")
	}
	if nonzero < 2 {
		return result("empty")
	}
	j.Status = "submitted"
	return result("ok")
}

func (b *books) approve(j *journal, actor string) wire.Result {
	if j.Status != "submitted" {
		return result("conflict")
	}
	unit := b.Centers[j.Center]
	if !b.authorized(actor, "approve") || actor == j.Preparer || actor == unit.Manager {
		return result("forbidden")
	}
	spent := unit.Spent
	for id, total := range b.preview(j) {
		a := b.Accounts[id]
		if a.Frozen {
			return result("frozen")
		}
		if a.Kind == "expense" {
			spent += total
		}
	}
	if spent > unit.Limit {
		return result("budget")
	}

	// Trials need gross movements even when several lines net to zero.
	for _, id := range j.Lines {
		l := b.Lines[id]
		if l.Status == "active" {
			b.post(l)
		}
	}
	unit.Spent = spent
	j.Status, j.Approver = "posted", actor
	return result("ok")
}
