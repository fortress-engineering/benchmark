package domain

type Buyer struct {
	Currency, Status                   string
	Limit, Terms, Exposure, RealizedFX int
}

func NewBuyer(currency string, limit, terms int) (*Buyer, Fault) {
	if terms < 1 || terms > 90 {
		return nil, Invalid
	}
	b := &Buyer{Currency: currency, Terms: terms, Status: "active"}
	if f := b.SetLimit(limit); f != "" {
		return nil, f
	}
	return b, ""
}

func (b *Buyer) SetLimit(limit int) Fault {
	if limit < 1 || limit > 1_000_000_000_000 {
		return Invalid
	}
	if limit < b.Exposure {
		return "exposure"
	}
	b.Limit = limit
	return ""
}

func (b *Buyer) Block(block bool) Fault {
	if block == (b.Status == "blocked") {
		return Conflict
	}
	if block {
		b.Status = "blocked"
	} else {
		b.Status = "active"
	}
	return ""
}

type TradeAging struct{ NotDue, Days1to30, Days31to60, Older int }

func (a *TradeAging) Include(i Receivable, today int) {
	principal := i.Base - i.PaidBase
	switch days := today - i.Due; {
	case days <= 0:
		a.NotDue += principal
	case days <= 30:
		a.Days1to30 += principal
	case days <= 60:
		a.Days31to60 += principal
	default:
		a.Older += principal
	}
}
func (a TradeAging) PastDue() int { return a.Days1to30 + a.Days31to60 + a.Older }

type BuyerStatement struct {
	Buyer                                         string
	Day, Exposure, PastDue, RealizedFX, Unapplied int
}
