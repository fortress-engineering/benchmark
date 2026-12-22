package model

type Carrier struct {
	Dispatcher, Status string
	Capacity           int
}

func (c *Carrier) Ready() string {
	if c == nil {
		return "missing"
	}
	if c.Status != "ready" {
		return "conflict"
	}
	return ""
}

type Shipment struct {
	Batch, License, Sender, Carrier, Status, Receiver string
	Units, Day, Arrived, Received, Price, Settlement  int
}

func (s *Shipment) Require(status string) string {
	if s == nil {
		return "missing"
	}
	if s.Status != status {
		return "conflict"
	}
	return ""
}

func (s Shipment) Occupies(carrier string, day int) bool {
	if s.Carrier != carrier || s.Day != day {
		return false
	}
	switch s.Status {
	case "assigned", "securing", "loaded", "cancelling", "dispatching", "enroute":
		return true
	}
	return false
}

func (s Shipment) Independent(actor, dispatcher string) bool {
	return actor != s.Sender && actor != dispatcher
}

func (s Shipment) Missing() int {
	if s.Arrived == 0 {
		return 0
	}
	return s.Units - s.Received
}

func (s Shipment) Exposure() int { return s.Missing() * s.Price }

func (s *Shipment) Receive(actor, dispatcher string, units, day int) string {
	if !s.Independent(actor, dispatcher) {
		return "separation"
	}
	if units < 0 || units > s.Units {
		return "invalid"
	}
	s.Receiver, s.Received, s.Arrived = actor, units, day
	s.Status = "delivered"
	if units < s.Units {
		s.Status = "short"
	}
	return ""
}

func (s *Shipment) Survey(actor, dispatcher string, price int) string {
	if actor == s.Receiver || actor == dispatcher {
		return "separation"
	}
	if price <= 0 || price > 1000000 {
		return "invalid"
	}
	s.Price, s.Status = price, "surveyed"
	return ""
}
func (s *Shipment) Recover(units int) string {
	if err := s.Require("surveyed"); err != "" {
		return err
	}
	if units <= 0 || units > s.Missing() {
		return "invalid"
	}
	s.Received += units
	if s.Received == s.Units {
		s.Status = "delivered"
	}
	return ""
}
func (s *Shipment) Settle(amount int) string {
	if err := s.Require("surveyed"); err != "" {
		return err
	}
	if amount < 0 || amount > s.Exposure() {
		return "invalid"
	}
	s.Settlement, s.Status = amount, "settled"
	return ""
}
