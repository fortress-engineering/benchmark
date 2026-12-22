package core

func (s service) outbox(c Command, d State) string {
	if c.Op == "subscribe" {
		if _, ok := d.Customers[c.Customer]; !ok {
			return "unknown_customer"
		}
		s.store.Subscribe(c.Customer, c.Active)
		return "ok"
	}
	n, ok := d.Notices[c.ID]
	if !ok {
		return "unknown_notice"
	}
	switch {
	case c.Op == "retry" && n.Status == "dead":
		n.Attempts = 0
		n.Status = "pending"
	case c.Op == "deliver" && n.Status == "pending":
		n.Attempts++
		if !c.Failed {
			n.Status = "delivered"
		} else if n.Attempts >= 3 {
			n.Status = "dead"
		}
	default:
		return "conflict"
	}
	s.store.SaveNotice(c.ID, n)
	return "ok"
}
