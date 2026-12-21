package sales

type Cents int
type Change struct {
	Action   string
	Payment  Cents
	Released int
}
type Order struct {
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
	return &Order{buyer, item, n, amount, "reserved"}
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
	return change, "ok"
}
