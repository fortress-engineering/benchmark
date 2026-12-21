package entity

type Sale struct {
	Buyer, Item      string
	Quantity, Charge int
	Phase            string
}

func Reserve(buyer, item string, n, price int) Sale {
	gross := n * price
	if n >= 10 {
		gross -= (gross + 4) / 10
	}
	return Sale{buyer, item, n, gross, "reserved"}
}
func (s Sale) Captured() int {
	if s.Phase == "paid" || s.Phase == "shipped" {
		return s.Charge
	}
	return 0
}
func (s Sale) Committed() int {
	if s.Phase == "cancelled" || s.Phase == "returned" {
		return 0
	}
	return s.Quantity
}
func (s *Sale) Change(action string, decline bool) string {
	switch {
	case action == "pay" && s.Phase == "reserved":
		if decline {
			return "declined"
		}
		s.Phase = "paid"
	case action == "ship" && s.Phase == "paid":
		s.Phase = "shipped"
	case action == "cancel" && (s.Phase == "paid" || s.Phase == "reserved"):
		s.Phase = "cancelled"
	case action == "return" && s.Phase == "shipped":
		s.Phase = "returned"
	default:
		return "conflict"
	}
	return "ok"
}
