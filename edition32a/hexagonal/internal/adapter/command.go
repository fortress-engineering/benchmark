package adapter

import (
	"pilot/internal/settlement"
	"pilot/wire"
)

func Handle(execute settlement.Execute, c wire.Command) wire.View {
	report := execute(settlement.Command{
		Op: c.Op, ID: c.ID, Key: c.Key, Units: c.Units, Total: c.Total,
	})
	view := wire.View{
		Code: report.Code, Period: report.Period, Net: report.Net,
		Remaining: report.Remaining,
	}
	if c.Version == 1 {
		return view
	}
	view.Closed = report.Closed
	view.Credits = make(map[string]wire.Credit, len(report.Credits))
	for key, credit := range report.Credits {
		view.Credits[key] = wire.Credit{
			ID: credit.OrderID, Status: credit.Status,
			Units: credit.Units, Amount: credit.Amount,
			Posted: credit.Posted, Reversed: credit.Reversed,
		}
	}
	return view
}
