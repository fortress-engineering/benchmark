// Package ledger owns quantity allocation and monetary postings for one merchant.
package ledger

const (
	Pending  = "pending"
	Settled  = "settled"
	Reversed = "reversed"
)

type Order struct {
	Units, Total, Granted int
}

func (o Order) Remaining() int { return o.Units - o.Granted }

// Cumulative floors allocate all cents when the final unit is granted.
// Even at the import limits the intermediate product fits in a 64-bit int.
func (o Order) allocation(units int) int { return o.Total * units / o.Units }

type Credit struct {
	OrderID, Status  string
	Units, Amount    int
	Posted, Reversed int
}

// Ledger exposes its full snapshot for persistence. Apply changes through
// its methods so that the current balance and posting history stay in sync.
type Ledger struct {
	Period, Net int
	Orders      map[string]Order
	Credits     map[string]Credit
	Closed      map[int]int
}

func New() *Ledger {
	return &Ledger{
		Period:  1,
		Orders:  make(map[string]Order),
		Credits: make(map[string]Credit),
		Closed:  make(map[int]int),
	}
}

func validUnits(units int) bool { return units >= 1 && units <= 10_000 }

func (l *Ledger) Import(id string, units, total int) string {
	if id == "" || !validUnits(units) || total < 1 || total > 10_000_000_000 {
		return "invalid"
	}
	if _, exists := l.Orders[id]; exists {
		return "duplicate"
	}
	l.Orders[id] = Order{Units: units, Total: total}
	return "ok"
}

func (l *Ledger) Grant(key, id string, units int) string {
	if key == "" || id == "" || !validUnits(units) {
		return "invalid"
	}
	if old, exists := l.Credits[key]; exists {
		if old.OrderID == id && old.Units == units {
			return "ok"
		}
		return "conflict"
	}
	order, exists := l.Orders[id]
	if !exists {
		return "missing"
	}
	if units > order.Remaining() {
		return "shortage"
	}
	next := order.Granted + units
	amount := order.allocation(next) - order.allocation(order.Granted)
	if amount == 0 {
		return "dust"
	}
	order.Granted = next
	l.Orders[id] = order
	l.Credits[key] = Credit{OrderID: id, Status: Pending, Units: units, Amount: amount}
	return "ok"
}

func (l *Ledger) Confirm(key string) string {
	c, exists := l.Credits[key]
	if !exists {
		return "missing"
	}
	if c.Status == Pending {
		c.Status = Settled
		c.Posted = l.Period
		l.Net += c.Amount
		l.Credits[key] = c
	}
	return "ok"
}

// Reverse adjusts money in the open period. Granted units stay quarantined.
func (l *Ledger) Reverse(key string) string {
	c, exists := l.Credits[key]
	if !exists {
		return "missing"
	}
	if c.Status != Settled {
		return "conflict"
	}
	c.Status = Reversed
	c.Reversed = l.Period
	l.Net -= c.Amount
	l.Credits[key] = c
	return "ok"
}

func (l *Ledger) Close() {
	l.Closed[l.Period] = l.Net
	l.Period++
}
