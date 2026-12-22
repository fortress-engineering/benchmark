package sales

type Cents int
type Change struct {
	Action   string
	Payment  Cents
	Released int
}
type Order struct {
	due         int
	held        bool
	buyer, item string
	quantity    int
	amount      Cents
	stage       string
}

func Reserve(buyer, item string, n, unitPrice int) *Order {
	amount := Cents(n * unitPrice)
	if n >= 10 {
		amount = (amount*9 + 5) / 10
	}
	return &Order{buyer: buyer, item: item, quantity: n, amount: amount, stage: "reserved"}
}
func (o Order) Buyer() string { return o.buyer }
func (o Order) Item() string  { return o.item }
func (o Order) Quantity() int { return o.quantity }
func (o Order) Amount() Cents { return o.amount }
func (o Order) Stage() string { return o.stage }

func (o *Order) Apply(action string, declined bool) (Change, string) {
	change := Change{Action: action}
	switch action {
	case "pay":
		if o.stage != "reserved" {
			return change, "conflict"
		}
		if declined {
			return change, "declined"
		}
		change.Payment = o.amount
		o.stage = "paid"
	case "cancel":
		switch o.stage {
		case "paid":
			change.Payment = -o.amount
		case "reserved":
		default:
			return change, "conflict"
		}
		change.Released = o.quantity
		o.stage = "cancelled"
	case "ship":
		if o.stage != "paid" {
			return change, "conflict"
		}
		if o.held {
			return change, "held"
		}
		o.stage = "shipped"
	case "return":
		if o.stage != "shipped" {
			return change, "conflict"
		}
		change.Released = o.quantity
		change.Payment = -o.amount
		o.stage = "returned"
	default:
		return change, "unknown_operation"
	}
	o.held = false
	o.due = 0
	return change, "ok"
}

func (o Order) Due() int   { return o.due }
func (o Order) Held() bool { return o.held }

func (o *Order) Schedule(day, due int) string {
	if o.stage != "reserved" {
		return "conflict"
	}
	if due <= day || due > 365000 {
		return "invalid"
	}
	o.due = due
	return "ok"
}
func (o *Order) SetHold(on bool) string {
	if o.stage != "paid" || o.held == on {
		return "conflict"
	}
	o.held = on
	return "ok"
}
func (o *Order) Amend(n, price int, adjust func(int) bool) string {
	if o.stage != "reserved" {
		return "conflict"
	}
	if n < 1 || n > 10000 {
		return "invalid"
	}
	if !adjust(n - o.quantity) {
		return "shortage"
	}
	o.amount = Reserve(o.buyer, o.item, n, price).amount
	o.quantity = n
	return "ok"
}
