package entity

type Sale struct {
	Buyer, Item      string
	Quantity, Charge int
	Phase            string
	Due              int
	Held             bool
}

func Reserve(buyer, item string, n, price int) Sale {
	gross := n * price
	if n >= 10 {
		gross -= (gross + 4) / 10
	}
	return Sale{Buyer: buyer, Item: item, Quantity: n, Charge: gross, Phase: "reserved"}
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
		if s.Held {
			return "held"
		}
		s.Phase = "shipped"
	case action == "cancel" && (s.Phase == "paid" || s.Phase == "reserved"):
		s.Phase = "cancelled"
	case action == "return" && s.Phase == "shipped":
		s.Phase = "returned"
	default:
		return "conflict"
	}
	s.Held = false
	s.Due = 0
	return "ok"
}

func (s *Sale) SetHold(on bool) string {
	if s.Phase != "paid" || on == s.Held {
		return "conflict"
	}
	s.Held = on
	return "ok"
}

func (s *Sale) Schedule(now, due int) string {
	if s.Phase != "reserved" {
		return "conflict"
	}
	if due <= now || due > 365000 {
		return "invalid"
	}
	s.Due = due
	return "ok"
}

func (s *Sale) Amend(units, available, price int) string {
	if s.Phase != "reserved" {
		return "conflict"
	}
	if units < 1 || units > 10000 {
		return "invalid"
	}
	if units > s.Quantity+available {
		return "shortage"
	}
	updated := Reserve(s.Buyer, s.Item, units, price)
	s.Quantity, s.Charge = updated.Quantity, updated.Charge
	return "ok"
}
