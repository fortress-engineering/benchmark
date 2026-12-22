package payables

type Aging struct {
	Current, FirstMonth, SecondMonth, Older, Disputed int
}

func (a Aging) Arrears() int { return a.FirstMonth + a.SecondMonth + a.Older }

// Disputes affect classification but never change the contractual value.
func (l Ledger) Aging(today int) map[string]Aging {
	balances := map[string]Aging{}
	for _, b := range l {
		if b.Status == "paid" {
			continue
		}
		a := balances[b.Vendor]
		amount := b.Allocated.Gross
		if b.Status == "disputed" {
			a.Disputed += amount
		}
		switch age := today - b.Due; {
		case age <= 0:
			a.Current += amount
		case age <= 30:
			a.FirstMonth += amount
		case age <= 60:
			a.SecondMonth += amount
		default:
			a.Older += amount
		}
		balances[b.Vendor] = a
	}
	return balances
}
