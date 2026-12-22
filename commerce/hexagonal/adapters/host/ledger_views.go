package host

import (
	"fmt"
	"strconv"
	"strings"

	"network/application"
	"network/ledger"
	"network/wire"
)

func ledgerAmounts(amounts map[string]int) wire.Result {
	rows := make(map[string]string, len(amounts))
	for key, v := range amounts {
		rows[key] = strconv.Itoa(v)
	}
	return wire.Result{Code: "ok", Rows: rows}
}

func ledgerView(b *ledger.Books, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "allowance":
		if v := b.Centers[id]; v != nil {
			return row(id, b.Period, v.Manager, v.Limit, v.Spent, v.Limit-v.Spent)
		}
	case "detail":
		if v := b.Lines[id]; v != nil {
			status := "active"
			if v.Removed {
				status = "removed"
			}
			return row(id, v.Journal, v.Account, v.Amount, status)
		}
	case "preview":
		if j := b.Journals[id]; j != nil {
			return ledgerAmounts(b.Preview(j))
		}
	case "split":
		if v := b.Distributions[id]; v != nil {
			return ledgerAmounts(v)
		}
	case "source":
		if j := b.Journals[id]; j != nil {
			source := j.Source
			return row(id, source.Kind, strings.Replace(source.Reference, "P:", "P~", 1), source.Value)
		}
	case "status":
		if j := b.Journals[id]; j != nil {
			fields := []any{j.Center, j.Period, j.Preparer, j.Status, j.Approver}
			if c.Version != 1 {
				fields = append(fields, j.Reason, j.Original)
			}
			return row(id, fields...)
		}
	case "trial", "historical":
		var v ledger.Trial
		if c.Op == "historical" {
			historical, s := b.Historical(id, c.Day)
			if s != application.OK {
				return reply(s)
			}
			v = historical
		} else {
			a := b.Accounts[id]
			if a == nil {
				return reply(application.Missing)
			}
			v = a.Current
		}
		fields := []any{b.Accounts[id].Kind, v.Opening, v.Debit, v.Credit}
		if c.Op == "trial" || c.Version != 1 {
			fields = append(fields, v.Closing())
		}
		return row(id, fields...)
	case "income":
		if v, ok := b.Statements[c.Day]; ok {
			return row(strconv.Itoa(c.Day), v.Revenue, v.Expenses, v.Revenue-v.Expenses, v.Auditor, v.Count)
		}
	case "chain":
		chain, s := b.Chain(id)
		if s != application.OK {
			return reply(s)
		}
		rows := make(map[string]string)
		for key, j := range chain {
			rows[key] = fmt.Sprintf("%s:%d:%s", j.Reason, j.Period, j.Approver)
		}
		return wire.Result{Code: "ok", Rows: rows}
	}
	return reply(application.Missing)
}
