package shop

func (s *Store) notify(c Command) string {
	if c.Op == "subscribe" {
		if _, ok := s.Customers[c.Customer]; !ok {
			return "unknown_customer"
		}
		if c.Active {
			s.Subscriptions[c.Customer] = true
		} else {
			delete(s.Subscriptions, c.Customer)
		}
		return "ok"
	}
	notice, ok := s.Notices[c.ID]
	if !ok {
		return "unknown_notice"
	}
	if c.Op == "retry" {
		if notice.Status != "dead" {
			return "conflict"
		}
		notice.Status = "pending"
		notice.Attempts = 0
	} else {
		if notice.Status != "pending" {
			return "conflict"
		}
		notice.Attempts++
		if !c.Failed {
			notice.Status = "delivered"
		} else if notice.Attempts == 3 {
			notice.Status = "dead"
		}
	}
	s.Notices[c.ID] = notice
	return "ok"
}
