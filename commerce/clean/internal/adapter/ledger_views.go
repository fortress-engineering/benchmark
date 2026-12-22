package adapter

import (
	"fmt"
	"strconv"
	"strings"

	"network/internal/application"
	"network/internal/domain"
)

func presentLedger(result application.Result, op string, version int) map[string]string {
	rows := make(map[string]string)
	key := result.Key
	switch v := result.View.(type) {
	case application.Allowance:
		rows[key] = row(v.Period, v.Manager, v.Limit, v.Spent, v.Limit-v.Spent)
	case application.LineDetail:
		rows[key] = row(v.Journal, v.Account, v.Amount, v.Status)
	case map[string]int:
		for account, n := range v {
			rows[account] = strconv.Itoa(n)
		}
	case domain.Recognition:
		rows[key] = row(v.Kind, strings.Replace(v.Reference, "P:", "P~", 1), v.Value)
	case domain.Journal:
		base := row(v.Center, v.Period, v.Preparer, v.Status, v.Approver)
		if version != 1 {
			base = row(base, v.Reason, v.Original)
		}
		rows[key] = base
	case domain.Trial:
		base := row(v.Kind, v.Opening, v.Debit, v.Credit)
		if op != "historical" || version != 1 {
			base = row(base, v.Closing())
		}
		rows[key] = base
	case application.IncomeReport:
		rows[strconv.Itoa(v.Day)] = row(v.Revenue, v.Expenses, v.Revenue-v.Expenses, v.Auditor, v.Count)
	case application.AdjustmentChain:
		for id, j := range v {
			rows[id] = row(j.Reason, j.Period, j.Approver)
		}
	default:
		panic(fmt.Sprintf("unhandled ledger view %T", v))
	}
	return rows
}
