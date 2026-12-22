package adapter

import (
	"fmt"
	"strings"

	"network/internal/application"
	"network/internal/domain"
)

func presentScheduler(result application.Result, version int) map[string]string {
	rows := make(map[string]string)
	switch v := result.View.(type) {
	case domain.WorkflowPlan:
		for id, m := range v {
			rows[id] = row(m.Direct, m.Ancestors, m.Depth, m.Descendants)
		}
	case domain.WorkflowImpact:
		for id, m := range v {
			rows[id] = row(m.Status, m.Depth, m.Blocking)
		}
	default:
		rows[result.Key] = schedulerRow(v, version)
	}
	return rows
}

func schedulerRow(view any, version int) string {
	switch v := view.(type) {
	case domain.WorkChoice:
		return row(v.Job, v.Score, v.Ready)
	case domain.WorkflowProgress:
		base := row(v.Lane, v.Owner, v.Status)
		if version == 1 {
			return base
		}
		return row(base, v.Waiting, v.Leased, v.Dead, v.Succeeded, v.Cancelled)
	case domain.WorkItem:
		key := v.Key
		if v.Kind == "payment" && strings.HasPrefix(key, "P:") {
			key = "P~" + key[2:]
		}
		base := row(v.Run, v.Kind, key, v.Status)
		if version == 1 {
			return base
		}
		return row(base, v.Ready, v.Attempts, v.Redrives, v.CurrentLease)
	case domain.WorkLease:
		renewed := 0
		if v.Renewed {
			renewed = 1
		}
		return row(v.Job, v.Worker, v.Start, v.End, renewed, v.Status, v.FinishedDay)
	case domain.LaneHistory:
		base := row(v.Lane, v.Day, v.Issued, v.Active, v.Expired, v.Failed, v.Done)
		if version == 1 {
			return base
		}
		return row(base, v.Occupied, v.Dead)
	default:
		panic(fmt.Sprintf("unhandled scheduler view %T", view))
	}
}
