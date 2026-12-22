package main

import (
	"fmt"
	"network/decision"
	"network/wire"
	"strconv"
	"strings"
)

func ledgerAmounts(amounts map[string]int) wire.Result {
	rows := map[string]string{}
	for key, amount := range amounts {
		rows[key] = strconv.Itoa(amount)
	}
	return wire.Result{Code: "ok", Rows: rows}
}

func (l generalLedger) read(c wire.Command) (wire.Result, bool) {
	id, period := c.ID, l.Books.Current
	r := l.Register
	j := r.Entries[id]
	switch c.Op {
	case "allowance":
		if center := l.Centers[id]; center != nil {
			b := center.Budgets[period]
			return row(id, "%d:%s:%d:%d:%d", period, center.Manager, b.Limit, b.Spent, b.Limit-b.Spent), true
		}
	case "split":
		if shares := r.Splits[id]; shares != nil {
			return ledgerAmounts(shares), true
		}
	case "detail":
		if owner, ok := r.LineOwners[id]; ok {
			line := r.Entries[owner].Lines[id]
			return row(id, "%s:%s:%d:%s", owner, line.Account, line.Amount, line.Status), true
		}
	case "preview":
		if j != nil {
			return ledgerAmounts(j.Preview()), true
		}
	case "source":
		if j != nil {
			s := j.Source
			return row(id, "%s:%s:%d", optional(s.Kind), optional(strings.Replace(s.Reference, "P:", "P~", 1)), s.Value), true
		}
	case "status":
		if j != nil {
			result := row(id, "%s:%d:%s:%s:%s", j.Center, j.Period, j.Preparer, j.Status, optional(j.Approver))
			if c.Version != 1 {
				result.Rows[id] += ":" + j.Reason + ":" + optional(j.Original)
			}
			return result, true
		}
	case "trial", "historical":
		day := period
		if c.Op == "historical" {
			if c.Day < 1 || c.Day >= period {
				return answer(decision.Missing), true
			}
			day = c.Day
		}
		if a := l.Chart[id]; a != nil && a.Opened <= day {
			t := l.Books.Trial(id, day)
			result := row(id, "%s:%d:%d:%d", a.Kind, t.Opening, t.Debit, t.Credit)
			if c.Op != "historical" || c.Version != 1 {
				result.Rows[id] += ":" + strconv.Itoa(t.Closing())
			}
			return result, true
		}
	case "income":
		if p := l.Books.Periods[c.Day]; p != nil && c.Day < period {
			return row(strconv.Itoa(c.Day), "%d:%d:%d:%s:%d", p.Revenue, p.Expenses, p.Revenue-p.Expenses, p.Auditor, p.Count), true
		}
	case "chain":
		chain, d := r.Chain(id)
		if d != decision.OK {
			return answer(d), true
		}
		rows := map[string]string{}
		for key, adj := range chain {
			rows[key] = fmt.Sprintf("%s:%d:%s", adj.Reason, adj.Period, adj.Approver)
		}
		return wire.Result{Code: "ok", Rows: rows}, true
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
