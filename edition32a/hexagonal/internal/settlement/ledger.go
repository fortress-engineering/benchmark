package settlement

type Ledger struct {
	Period, Net int
	Closed      map[int]int
	Orders      map[string]Order
	Credits     map[string]Credit
}

type Order struct {
	Units, Total, Granted int
}

type Credit struct {
	OrderID, Status                 string
	Units, Amount, Posted, Reversed int
}

const (
	pending  = "pending"
	settled  = "settled"
	reversed = "reversed"
	maxUnits = 10_000
)

func NewLedger() Ledger {
	return Ledger{
		Period:  1,
		Closed:  make(map[int]int),
		Orders:  make(map[string]Order),
		Credits: make(map[string]Credit),
	}
}

func (l *Ledger) register(id string, units, total int) string {
	if id == "" || units < 1 || units > maxUnits || total < 1 || total > 10_000_000_000 {
		return "invalid"
	}
	if _, exists := l.Orders[id]; exists {
		return "duplicate"
	}
	l.Orders[id] = Order{Units: units, Total: total}
	return "ok"
}

func (l *Ledger) grant(key, id string, units int) string {
	if key == "" || id == "" || units < 1 || units > maxUnits {
		return "invalid"
	}
	if prior, exists := l.Credits[key]; exists {
		if prior.OrderID == id && prior.Units == units {
			return "ok"
		}
		return "conflict"
	}
	order, exists := l.Orders[id]
	if !exists {
		return "missing"
	}
	next := order.Granted + units
	if next > order.Units {
		return "shortage"
	}
	// Successive floors distribute every cent by the final grant.
	// The largest product is 10^14 on the required 64-bit host.
	amount := order.Total*next/order.Units - order.Total*order.Granted/order.Units
	if amount == 0 {
		return "dust"
	}
	order.Granted = next
	l.Orders[id] = order
	l.Credits[key] = Credit{OrderID: id, Status: pending, Units: units, Amount: amount}
	return "ok"
}

func (l *Ledger) reverse(key string) string {
	credit, exists := l.Credits[key]
	if !exists {
		return "missing"
	}
	if credit.Status != settled {
		return "conflict"
	}
	// A correction affects this period's money only. Units stay quarantined.
	credit.Status = reversed
	credit.Reversed = l.Period
	l.Net -= credit.Amount
	l.Credits[key] = credit
	return "ok"
}

func (l *Ledger) closePeriod() {
	l.Closed[l.Period] = l.Net
	l.Period++
}
