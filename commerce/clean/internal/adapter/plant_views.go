package adapter

import (
	"fmt"
	"network/internal/application"
	"network/internal/domain"
)

func presentPlant(r application.Result, version int) map[string]string {
	rows := make(map[string]string)
	switch v := r.View.(type) {
	case application.Standards:
		for id, line := range v {
			rows[id] = row(line.SKU, line.Required, line.Cost)
		}
	case application.Needs:
		for id, line := range v {
			rows[id] = row(line.SKU, line.Required, line.Drawn, line.Used)
		}
	case map[string]application.LotUse:
		for id, u := range v {
			rows[id] = row(u.SKU, u.Units, u.Status, u.Good, u.Stocked)
		}
	case map[string]application.MaterialSource:
		for id, s := range v {
			rows[id] = row(s.Lot, s.SKU, s.Units)
		}
	case domain.Recipe:
		rows[r.Key] = row(v.SKU, v.Minutes, v.Author, v.Approver, v.Status)
	case domain.Roster:
		rows[r.Key] = row(v.Site, v.Team, v.Day, v.Minutes, v.Free, v.Rate)
	case domain.Job:
		base := row(v.Recipe, v.Shift, v.Target, v.Due, v.Planner, v.Status)
		if version != 1 {
			base = row(base, v.ActualMinutes, v.Yield, v.FinishDay)
		}
		rows[r.Key] = base
	case domain.Slip:
		rows[r.Key] = row(v.Job, v.Ingredient, v.Units, v.Price, v.Lot, v.Status)
	case domain.Disruption:
		rows[r.Key] = row(v.Tool, v.Safety, v.Power, v.LostDays)
	case domain.Inspection:
		rows[r.Key] = row(v.Tested, v.Defects, v.Signer, v.Good, v.Stocked)
	case domain.Variance:
		rows[r.Key] = row(v.Standard, v.MaterialDelta, v.LaborDelta, v.Actual, v.UnitCost, v.Remainder, v.Loss, v.LateDays)
	case domain.JobEntry:
		rows[r.Key] = row(v.Job, v.Day, v.Actor, v.Inventory, v.Loss, v.Materials, v.Labor)
	case domain.FactoryStatement:
		base := row(v.Site, v.Day, v.Inventory, v.Loss, v.Materials, v.Labor)
		if version != 1 {
			base = row(base, v.Unposted)
		}
		rows[r.Key] = base
	default:
		panic(fmt.Sprintf("unhandled plant view %T", v))
	}
	return rows
}
