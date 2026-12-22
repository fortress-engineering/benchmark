package transit

func (s *Shipment) Missing() int {
	if s.Arrived == 0 {
		return 0
	}
	return s.Units - s.Received
}

func (s *Shipment) Exposure() int { return s.Missing() * s.Price }

func (l *Ledger) Receive(id, actor string, units int) string {
	s := l.Shipments[id]
	if failure := s.require("enroute"); failure != "" {
		return failure
	}
	if actor == s.Sender || actor == l.Carriers[s.Carrier].Dispatcher {
		return "separation"
	}
	if units < 0 || units > s.Units {
		return "invalid"
	}
	s.Receiver, s.Arrived, s.Received = actor, l.Today, units
	s.Status = "short"
	if s.Missing() == 0 {
		s.Status = "delivered"
	}
	return ""
}

func (l *Ledger) Survey(id, actor string, price int) string {
	s := l.Shipments[id]
	if failure := s.require("short"); failure != "" {
		return failure
	}
	if actor == s.Receiver || actor == l.Carriers[s.Carrier].Dispatcher {
		return "separation"
	}
	if !positive(price) {
		return "invalid"
	}
	s.Price, s.Status = price, "surveyed"
	return ""
}

func (l *Ledger) Recover(id string, units int) string {
	s := l.Shipments[id]
	if failure := s.require("surveyed"); failure != "" {
		return failure
	}
	if !positive(units) || units > s.Missing() {
		return "invalid"
	}
	s.Received += units
	if s.Missing() == 0 {
		s.Status = "delivered"
	}
	return ""
}

func (l *Ledger) Settle(id string, amount int) string {
	s := l.Shipments[id]
	if failure := s.require("surveyed"); failure != "" {
		return failure
	}
	if amount < 0 || amount > s.Exposure() {
		return "invalid"
	}
	s.Settlement, s.Status = amount, "settled"
	return ""
}

type Arrival struct {
	Day, Delay, Received, Missing int
}

func (l *Ledger) Arrivals(carrier string) (map[string]Arrival, string) {
	if l.Carriers[carrier] == nil {
		return nil, "missing"
	}
	arrivals := make(map[string]Arrival)
	for id, s := range l.Shipments {
		if s.Carrier == carrier && s.Arrived != 0 {
			arrivals[id] = Arrival{Day: s.Arrived, Delay: s.Arrived - s.Day, Received: s.Received, Missing: s.Missing()}
		}
	}
	return arrivals, ""
}
