package commerce

import (
	"orders/internal/spares"
	"orders/internal/trade"
)

func (d *Desk) entitlement(key string) spares.Entitlement {
	a, found := d.exchanges.Lookup(key)
	if !found {
		return spares.Entitlement{}
	}
	shipped := d.shipped(a.Order)
	return spares.Entitlement{
		SKU: d.sales[a.Order].Item(), Units: a.Units,
		Approved: shipped && a.Status == "approved",
		Replaced: shipped && a.Status == "replaced",
	}
}

func (d *Desk) logistics(c Command) string {
	w, n := c.Work, d.spares
	switch c.Op {
	case "depot":
		return n.Establish(w.Key, w.Limit)
	case "pause":
		return n.Pause(w.Key, w.Active)
	case "inbound":
		return n.Inbound(w.To, w.Key, w.SKU, w.Ref, w.Units, w.Amount, w.Day, d.day, d.stock[w.SKU] != nil)
	case "isolate":
		return n.Isolate(w.Key, w.Active)
	case "count":
		return n.Count(w.Key, w.Actor, w.Units, d.day)
	case "move":
		return n.Transfer(w.Key, w.Ref, w.To, w.Units, d.day)
	case "arrive":
		return n.Arrive(w.Key, w.Ref)
	case "divert":
		return n.Divert(w.Key)
	case "pick":
		return n.Pick(w.Key, w.Ref, w.From, d.day, d.entitlement(w.Ref))
	case "releasepick":
		return n.ReleasePick(w.Key)
	case "dispatch":
		return n.Dispatch(w.Key, d.day, d.entitlement)
	case "rma":
		return n.AuthorizeReturn(w.Key, w.Ref, d.day)
	case "receiveback":
		return n.ReceiveBack(w.Key)
	case "dispose":
		return n.Dispose(w.Key, w.Active, d.day)
	case "recall":
		return n.Recall(w.Key, w.Ref)
	case "policy":
		return n.SetPolicy(w.Key, w.From, w.SKU, w.Units, w.Limit, d.stock[w.SKU] != nil)
	default:
		return n.Forecast(w.Key, w.Day, d.day)
	}
}

func pickedLines(lines []spares.Line) []trade.Line {
	result := make([]trade.Line, len(lines))
	for i, line := range lines {
		result[i] = trade.Line(line)
	}
	return result
}

func (d *Desk) sparesReport() trade.Logistics {
	s := d.spares.Snapshot()
	report := trade.Logistics{
		Depots: make(map[string]trade.Depot), Bins: make(map[string]trade.Bin),
		Moves: make(map[string]trade.Move), Picks: make(map[string]trade.Pick),
		RMAs: make(map[string]trade.RMA), Recalls: make(map[string]trade.Recall),
		Policies: make(map[string]trade.Policy), Forecasts: make(map[string]trade.Forecast),
	}
	for k, v := range s.Depots {
		report.Depots[k] = trade.Depot(v)
	}
	for k, v := range s.Bins {
		report.Bins[k] = trade.Bin(v)
	}
	for _, v := range s.Counts {
		report.Counts = append(report.Counts, trade.Count(v))
	}
	for k, v := range s.Moves {
		report.Moves[k] = trade.Move(v)
	}
	for k, v := range s.Picks {
		report.Picks[k] = trade.Pick{
			Warranty: v.Warranty, Site: v.Site, Status: v.Status,
			Lines: pickedLines(v.Lines), Value: v.Value, SentDay: v.SentDay,
		}
	}
	for k, v := range s.RMAs {
		report.RMAs[k] = trade.RMA(v)
	}
	for k, v := range s.Recalls {
		report.Recalls[k] = trade.Recall(v)
	}
	for k, v := range s.Policies {
		report.Policies[k] = trade.Policy(v)
	}
	for k, v := range s.Forecasts {
		report.Forecasts[k] = trade.Forecast(v)
	}
	return report
}
