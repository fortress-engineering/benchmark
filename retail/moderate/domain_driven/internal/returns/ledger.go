package returns

import "orders/internal/forms"

// Recovery is a supplier obligation. It never reverses merchandise receipts.
type finding struct {
	by                   string
	damaged, outstanding int
}
type Ledger map[string]*finding

func (l Ledger) Inspect(id, user, role string, total, n int) string {
	if user == "" || role != "quality" {
		return "forbidden"
	}
	if l[id] != nil {
		return "duplicate"
	}
	if n < 0 || n > total {
		return "invalid"
	}
	l[id] = &finding{user, n, n}
	return "ok"
}
func (l Ledger) Collect(id, user, role string, n int) string {
	record := l[id]
	if record == nil {
		return "unknown_inspection"
	}
	if role != "supplier" || record.by == user || user == "" {
		return "forbidden"
	}
	if n < 1 || n > record.outstanding {
		return "capacity"
	}
	record.outstanding -= n
	return "ok"
}
func (l Ledger) View() map[string]forms.Inspection {
	result := map[string]forms.Inspection{}
	for id, r := range l {
		result[id] = forms.Inspection{Inspector: r.by, Damaged: r.damaged, Recovered: r.damaged - r.outstanding}
	}
	return result
}
