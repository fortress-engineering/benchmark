package ledger

import "network/wire"

type account struct {
	Kind, Parent   string
	Group          bool
	Depth, Created int
	Frozen         bool
	Current        balance
	History        []balance
}

func (b *books) createAccount(c wire.Command) wire.Result {
	if b.Accounts[c.ID] != nil {
		return result("duplicate")
	}
	a := &account{Parent: c.Ref, Depth: 1, Created: b.Period, Group: c.Op == "group"}
	if a.Group {
		switch c.Kind {
		case "asset", "expense", "equity", "debt", "income":
			a.Kind = c.Kind
		default:
			return result("invalid")
		}
	}
	if !a.Group || c.Ref != "" {
		parent := b.Accounts[c.Ref]
		if parent == nil {
			return result("missing")
		}
		if !parent.Group || (a.Group && parent.Kind != a.Kind) {
			return result("mismatch")
		}
		a.Kind = parent.Kind
		a.Depth = parent.Depth + 1
		if a.Group && a.Depth > 6 {
			return result("limit")
		}
	}
	b.Accounts[c.ID] = a
	return result("ok")
}

func (b *books) checkPosting(id string) string {
	a := b.Accounts[id]
	if a == nil {
		return "missing"
	}
	if a.Group {
		return "mismatch"
	}
	return ""
}

func (b *books) changeFreeze(c wire.Command) wire.Result {
	if code := b.checkPosting(c.ID); code != "" {
		return result(code)
	}
	a := b.Accounts[c.ID]
	frozen := c.Op == "freeze"
	if a.Frozen == frozen {
		return result("conflict")
	}
	a.Frozen = frozen
	return result("ok")
}
