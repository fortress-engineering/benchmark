package equipment

type Statement struct{ Month, Gross, Expense, Loss, Carrying, Gain int }

// Loss and gain belong to the month of the event even if the component
// no longer contributes to the closing balance.
func Seal(month int, parts map[string]*Component, reviews map[string]*Assessment) (Statement, string) {
	s := Statement{Month: month}
	for _, review := range reviews {
		if review.Status == "proposed" {
			return Statement{}, "pending"
		}
		if review.Month == month {
			s.Loss += review.Loss
		}
	}
	for _, part := range parts {
		if part.Sale.Month == month {
			s.Gain += part.Sale.Gain
		}
		if !part.InUse() {
			continue
		}
		entry, posted := part.Charges[month]
		if part.Status == "service" && !posted {
			return Statement{}, "incomplete"
		}
		s.Gross += part.Cost
		s.Expense += entry.Charge
		s.Carrying += part.Book
	}
	if month >= 1200 {
		return Statement{}, "limit"
	}
	return s, ""
}
