package transit

type shipment struct {
	ID, Batch, License string
	Units              int
	Sender, Carrier    string
	Day                int
	Status             string
	Proof              arrival
}

func (s *shipment) unassign() string {
	if s.Status != "assigned" {
		return "conflict"
	}
	s.Carrier, s.Day, s.Status = "", 0, "planned"
	return ""
}

func (s *shipment) approve(today int, l *license, c *carrier, mandate, unit, actor string, signer signatory) string {
	if s.Status != "assigned" {
		return "conflict"
	}
	if s.Day != today {
		return "stale"
	}
	if l.Status != "active" {
		return "conflict"
	}
	if actor == s.Sender || actor == c.Dispatcher {
		return "separation"
	}
	if err := signer.sign(s.ID, mandate, unit, actor, s.Units); err != "" {
		return err
	}
	// Once securing, the authorization survives date and license changes.
	s.Status = "securing"
	return ""
}

func (s *shipment) reserve(b *batch, depot warehouse) string {
	if s.Status != "securing" {
		return "conflict"
	}
	if err := depot.reserve(s.ID, b.Site, b.SKU, s.Units); err != "" {
		return err
	}
	s.Status = "loaded"
	return ""
}

func (s *shipment) cancel(p rights) string {
	if s.Status != "planned" && s.Status != "assigned" {
		return "conflict"
	}
	p.release(s.Units)
	s.Status = "cancelled"
	return ""
}

func (s *shipment) recall() string {
	if s.Status != "loaded" {
		return "conflict"
	}
	s.Status = "cancelling"
	return ""
}

func (s *shipment) release(p rights, depot warehouse) string {
	if s.Status != "cancelling" {
		return "conflict"
	}
	if err := depot.cancel(s.ID); err != "" {
		return err
	}
	p.release(s.Units)
	s.Status = "cancelled"
	return ""
}

func (s *shipment) depart() string {
	if s.Status != "loaded" {
		return "conflict"
	}
	s.Status = "dispatching"
	return ""
}

func (s *shipment) dispatch(p rights, depot warehouse) string {
	if s.Status != "dispatching" {
		return "conflict"
	}
	if err := depot.dispatch(s.ID); err != "" {
		return err
	}
	p.send(s.Units)
	s.Status = "enroute"
	return ""
}
