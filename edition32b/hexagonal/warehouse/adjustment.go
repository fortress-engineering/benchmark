package warehouse

import "network/application"

type Adjustment struct {
	Site, SKU, Actor        string
	Before, Reserved, After int
}

func (i *Inventory) Adjust(id string, a Adjustment) application.Status {
	if prior, exists := i.Adjustments[id]; exists {
		if prior == a {
			return application.OK
		}
		return application.Conflict
	}
	if a.Before < 0 || a.Before > 1000000 || a.Reserved < 0 || a.Reserved > 1000000 || a.After < 0 || a.After > 1000000 {
		return application.Invalid
	}
	f := i.Facilities[a.Site]
	if f == nil {
		return application.Missing
	}
	if f.Status != "open" {
		return "frozen"
	}
	stock := f.Items[a.SKU]
	if stock.Saleable != a.Before || stock.Reserved != a.Reserved {
		return "stale"
	}
	if a.After < stock.Reserved {
		return application.Shortage
	}
	delta := a.After - a.Before
	if delta > f.Space {
		return "capacity"
	}
	stock.Saleable = a.After
	f.Items[a.SKU] = stock
	f.Space -= delta
	i.Adjustments[id] = a
	return application.OK
}
