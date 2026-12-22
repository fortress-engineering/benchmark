package charter

import (
	"fmt"
	"network/wire"
)

func row(id, format string, fields ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: fmt.Sprintf(format, fields...)}}
}

func (r *register) lookup(c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "generation":
		return row("schema", "%d:%d", r.Generation, r.Today)
	case "firm":
		if f := r.Companies[id]; f != nil {
			return row(id, "%s:%s:%s", f.Owner, f.Currency, f.Status)
		}
	case "unit":
		if u := r.Units[id]; u != nil {
			return row(id, "%s:%s:%d:%s", u.Company, u.Supervisor, u.Ceiling, u.Status)
		}
	case "permit":
		if m := r.Mandates[id]; m != nil {
			return row(id, "%s:%s:%s:%d:%d:%s:%d", m.Unit, m.Holder, m.Role, m.Budget, m.Expiry, m.Status, m.Spent)
		}
	case "terms":
		if r.Generation != 2 {
			return wire.Result{Code: "upgrade"}
		}
		if m := r.Mandates[id]; m != nil {
			parent := m.parent()
			if parent == "" {
				parent = "-"
			}
			return row(id, "%s:%d:%d:%d", parent, m.Terms.MaxCount, m.Terms.Count, m.remaining())
		}
	case "receipt":
		if rec, ok := r.Receipts[c.Key][id]; ok {
			return row(id, "%s:%s:%s:%s:%d:%d", rec.Mandate, rec.Unit, rec.Holder, rec.Role, rec.Amount, rec.SignedDay)
		}
	case "usage":
		if r.Units[id] != nil {
			actors := map[string]bool{}
			total, count := 0, 0
			r.visitReceipts(func(_, _ string, rec receipt) {
				if rec.Unit == id {
					actors[rec.Holder] = true
					total += rec.Amount
					count++
				}
			})
			return row(id, "%d:%d:%d", len(actors), total, count)
		}
	case "audit":
		if r.Mandates[id] != nil {
			rows := map[string]string{}
			r.visitReceipts(func(consumer, request string, rec receipt) {
				if rec.Mandate == id || r.Mandates[rec.Mandate].parent() == id {
					rows[consumer+"/"+request] = fmt.Sprintf("%s:%d:%d", rec.Mandate, rec.Amount, rec.SignedDay)
				}
			})
			return wire.Result{Code: "ok", Rows: rows}
		}
	}
	return wire.Result{Code: "missing"}
}
