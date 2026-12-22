package domain

type Balance struct {
	Cash, Reserved, Incoming, Blocked int
}

func (b Balance) Available() int { return b.Cash - b.Reserved - b.Blocked }

type Pocket struct {
	Unit, Company, Channel, Status string
	Balance
}

func (p *Pocket) Deposit(amount int) Failure {
	if p.Status != "open" {
		return Conflict
	}
	if !Positive(amount) {
		return Invalid
	}
	p.Cash += amount
	return ""
}

type Deposit struct {
	Pocket string
	Amount int
}

type Facility struct {
	Source, Target, Status       string
	Limit, Rate, Exposure, Tolls int
}

func (f *Facility) Amend(limit, rate int) Failure {
	if !Positive(limit) || rate < 0 || rate > 10000 {
		return Invalid
	}
	if limit < f.Exposure {
		return "exposure"
	}
	f.Limit, f.Rate = limit, rate
	return ""
}

type Transfer struct {
	Facility, Maker, Mandate, Approver, Status string
	Principal, Toll, Expiry                    int
}

func Draft(id string, facility Facility, maker string, amount, expiry, today int) (*Transfer, Failure) {
	if facility.Status != "active" {
		return nil, Conflict
	}
	if !Positive(amount) || !ValidThrough(today, expiry) {
		return nil, Invalid
	}
	return &Transfer{
		Facility: id, Maker: maker, Status: "draft",
		Principal: amount, Toll: (amount*facility.Rate + 5000) / 10000, Expiry: expiry,
	}, ""
}

// Settlement joins the live accounts and facility referenced by a transfer.
// The routing attributes are immutable, and the transfer owns its quoted toll.
type Settlement struct {
	Wire           *Transfer
	Route          *Facility
	Source, Target *Pocket
}

func (s Settlement) Reserve(today int, mandate, approver string) Failure {
	w := s.Wire
	if w.Status != "draft" {
		return Conflict
	}
	if today > w.Expiry {
		return "expired"
	}
	if s.Route.Status != "active" || s.Source.Status != "open" || s.Target.Status != "open" {
		return Conflict
	}
	if approver == w.Maker {
		return Separation
	}
	total := w.Principal + w.Toll
	if total > s.Source.Available() {
		return "funds"
	}
	if w.Principal > s.Route.Limit-s.Route.Exposure {
		return "limit"
	}
	s.Source.Reserved += total
	s.Target.Incoming += w.Principal
	s.Route.Exposure += w.Principal
	w.Mandate, w.Approver, w.Status = mandate, approver, "held"
	return ""
}

func (s Settlement) release() {
	w := s.Wire
	s.Source.Reserved -= w.Principal + w.Toll
	s.Target.Incoming -= w.Principal
	s.Route.Exposure -= w.Principal
}

func (s Settlement) Cancel() Failure {
	switch s.Wire.Status {
	case "draft":
	case "held", "ready":
		s.release()
	default:
		return Conflict
	}
	s.Wire.Status = "cancelled"
	return ""
}

func (s Settlement) RecordDecision(rejected bool) {
	if rejected {
		s.release()
		s.Wire.Status = "rejected"
	} else {
		s.Wire.Status = "sent"
	}
}

func (s Settlement) Post() Failure {
	w := s.Wire
	if w.Status != "sent" {
		return Conflict
	}
	s.release()
	s.Source.Cash -= w.Principal + w.Toll
	s.Target.Cash += w.Principal
	s.Target.Blocked += w.Principal
	s.Route.Tolls += w.Toll
	w.Status = "posted"
	return ""
}

func (w Transfer) CheckRecipient(actor string) Failure {
	if w.Status != "posted" {
		return Conflict
	}
	if actor == w.Maker || actor == w.Approver {
		return Separation
	}
	return ""
}

func (s Settlement) Accept() {
	s.Target.Blocked -= s.Wire.Principal
	s.Wire.Status = "final"
}

func (s Settlement) Compensate() {
	p := s.Wire.Principal
	s.Target.Cash -= p
	s.Target.Blocked -= p
	s.Source.Cash += p
	s.Wire.Status = "reversed"
}

type Payment struct {
	Source, Target, Channel string
	Principal, Toll         int
}

func (s Settlement) Payment() Payment {
	return Payment{
		Source: s.Route.Source, Target: s.Route.Target, Channel: s.Source.Channel,
		Principal: s.Wire.Principal, Toll: s.Wire.Toll,
	}
}

// Reconciliation includes the window after a peer commit but before its reply.
func (w Transfer) Consistent(peer string) bool {
	switch peer {
	case "absent":
		switch w.Status {
		case "draft", "held", "ready", "pending", "cancelled":
			return true
		}
	case "committed":
		switch w.Status {
		case "pending", "sent", "posted", "final", "contested", "recalling":
			return true
		}
	case "reversed":
		return w.Status == "recalling" || w.Status == "reversed"
	case "rejected":
		return w.Status == "pending" || w.Status == "rejected"
	}
	return false
}
