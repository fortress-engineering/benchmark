package adapter

import (
	"fmt"
	"network/internal/application"
	"network/internal/domain"
)

func presentCount(result application.Result, version int) map[string]string {
	rows := make(map[string]string)
	switch v := result.View.(type) {
	case application.DueLines:
		for id, d := range v {
			rows[id] = row(d.SKU, d.Due, d.Late, d.Priority)
		}
	default:
		rows[result.Key] = countRow(v, version)
	}
	return rows
}

func countRow(view any, version int) string {
	switch v := view.(type) {
	case domain.CountBin:
		return row(v.Sheet, v.Code, v.Status, v.First, v.Second, v.Final, v.Recorder, v.Checker, v.Resolver)
	case domain.CountExposure:
		return row(v.Bins, v.Unfinished, v.Contested, v.Resolved, v.Units)
	case domain.CountSheet:
		base := row(v.Line, v.Planner, v.Opened, v.Before, v.Reserved, v.Status)
		if version == 1 {
			return base
		}
		return row(base, v.Actual, v.Delta, v.Value, v.Cause, v.Analyst, v.Supervisor, v.Posted)
	case domain.CountLine:
		return row(v.Site, v.SKU, v.NextDue, v.Open, v.Applied, v.Exact, v.Short, v.Over)
	case domain.CountAudit:
		base := row(v.Site, v.Day, v.Applied, v.Obsolete, v.Abandoned, v.Within)
		if version == 1 {
			return base
		}
		return row(base, v.Net, v.Absolute, v.Largest, v.Due)
	default:
		panic(fmt.Sprintf("unhandled count view %T", view))
	}
}
