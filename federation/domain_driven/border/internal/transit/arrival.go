package transit

type arrival struct {
	Receiver                         string
	Day, Received, Price, Settlement int
}

func (s *shipment) missing() int {
	if s.Proof.Day == 0 {
		return 0
	}
	return s.Units - s.Proof.Received
}

func (s *shipment) exposure() int { return s.missing() * s.Proof.Price }

func (s *shipment) receive(c *carrier, actor string, units, today int) string {
	if s.Status != "enroute" {
		return "conflict"
	}
	if actor == s.Sender || actor == c.Dispatcher {
		return "separation"
	}
	if units < 0 || units > s.Units {
		return "invalid"
	}
	s.Proof = arrival{Receiver: actor, Day: today, Received: units}
	if s.missing() == 0 {
		s.Status = "delivered"
	} else {
		s.Status = "short"
	}
	return ""
}

func (s *shipment) survey(c *carrier, actor string, price int) string {
	if s.Status != "short" {
		return "conflict"
	}
	if actor == s.Proof.Receiver || actor == c.Dispatcher {
		return "separation"
	}
	if !positive(price) {
		return "invalid"
	}
	s.Proof.Price, s.Status = price, "surveyed"
	return ""
}

func (s *shipment) recover(units int) string {
	if s.Status != "surveyed" {
		return "conflict"
	}
	if !positive(units) || units > s.missing() {
		return "invalid"
	}
	s.Proof.Received += units
	if s.missing() == 0 {
		s.Status = "delivered"
	}
	return ""
}

func (s *shipment) settle(amount int) string {
	if s.Status != "surveyed" {
		return "conflict"
	}
	if amount < 0 || amount > s.exposure() {
		return "invalid"
	}
	s.Proof.Settlement, s.Status = amount, "settled"
	return ""
}
