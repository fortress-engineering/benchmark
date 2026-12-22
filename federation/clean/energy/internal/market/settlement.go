package market

type Consumption struct {
	Unit, Facility                         string
	First, Last, Import, Export, Estimates int
}

type Line struct {
	Round, Period, Status string
	Consumption
}

type Balance struct {
	Demand, Contracted, Buy, Sell, Charge, EstimatedSlots int
}

func (r *Round) Reconcile(lines []*Line, buyPrice, sellPrice int) {
	b := Balance{Contracted: r.Volume}
	for _, l := range lines {
		b.Demand += l.Import - l.Export
		b.EstimatedSlots += l.Estimates
		l.Status = "settled"
	}
	b.Buy = max(b.Demand-b.Contracted, 0)
	b.Sell = max(b.Contracted-b.Demand, 0)
	b.Charge = r.Volume*r.Price + b.Buy*buyPrice - b.Sell*sellPrice
	r.Balance = b
	r.Status = "balanced"
	if b.EstimatedSlots != 0 {
		r.Status = "provisional"
	}
}

type Invoice struct {
	Bid, Status  string
	Amount, Paid int
	Evidence     map[string]int
}

func (i *Invoice) Apply(wire string, principal int) {
	i.Evidence[wire] = principal
	i.Paid += principal
	i.Status = "partial"
	if i.Paid == i.Amount {
		i.Status = "paid"
	}
}

type Ledger struct {
	Rounds   map[string]*Round
	Bids     Bids
	Lines    map[string]*Line
	Invoices map[string]*Invoice
}

func NewLedger() Ledger {
	return Ledger{map[string]*Round{}, Bids{}, map[string]*Line{}, map[string]*Invoice{}}
}

func (l Ledger) Attached(round string) []*Line {
	var lines []*Line
	for _, line := range l.Lines {
		if line.Round == round && line.Status == "attached" {
			lines = append(lines, line)
		}
	}
	return lines
}

type Payment struct{ Volume, Amount int }

func (l Ledger) Payments(round string) (map[string]Payment, bool) {
	paid := map[string]int{}
	for _, i := range l.Invoices {
		if i.Status == "paid" {
			paid[i.Bid] = i.Paid
		}
	}
	result := map[string]Payment{}
	for id, b := range l.Bids {
		if b.Round == round && b.Status == "awarded" {
			amount, ok := paid[id]
			if !ok {
				return nil, false
			}
			result[b.Supplier] = Payment{b.Won, amount}
		}
	}
	return result, true
}
