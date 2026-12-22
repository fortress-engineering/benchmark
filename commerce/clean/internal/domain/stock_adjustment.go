package domain

type StockAdjustment struct {
	Site, SKU               string
	Before, Reserved, After int
	Actor                   string
}

func physical(n int) bool { return n >= 0 && n <= 1_000_000 }

func (a StockAdjustment) Valid() bool {
	return physical(a.Before) && physical(a.Reserved) && physical(a.After)
}

func (f *Facility) Adjust(a StockAdjustment) Fault {
	if f.Status != "open" {
		return "frozen"
	}
	stock := f.Items[a.SKU]
	if stock.Saleable != a.Before || stock.Reserved != a.Reserved {
		return "stale"
	}
	if a.After < stock.Reserved {
		return Shortage
	}
	delta := a.After - stock.Saleable
	if delta > f.Space() {
		return "capacity"
	}
	stock.Saleable = a.After
	f.Items[a.SKU] = stock
	f.Occupied += delta
	return ""
}
