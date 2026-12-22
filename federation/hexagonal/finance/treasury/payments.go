package treasury

type Payment struct {
	Facility                         string
	Principal, Toll, Expiry          int
	Maker, Mandate, Approver, Status string
}

func (b *Book) Draft(id, facility string, amount, expiry int, maker string) string {
	if b.Payments[id] != nil {
		return "duplicate"
	}
	f := b.Facilities[facility]
	if f == nil {
		return "missing"
	}
	if f.Status != "active" {
		return "conflict"
	}
	if !positive(amount) || expiry < b.Today || expiry > 365000 {
		return "invalid"
	}
	b.Payments[id] = &Payment{
		Facility: facility, Principal: amount, Toll: (amount*f.Rate + 5000) / 10000,
		Expiry: expiry, Maker: maker, Status: "draft",
	}
	return "ok"
}

// A transfer binds a payment to the three accounts affected by its
// reservation. Pocket identities and channels are immutable.
type Transfer struct {
	*Payment
	id       string
	today    int
	route    *Facility
	from, to *Pocket
}

func (b *Book) Transfer(id string) (*Transfer, string) {
	p := b.Payments[id]
	if p == nil {
		return nil, "missing"
	}
	f := b.Facilities[p.Facility]
	return &Transfer{p, id, b.Today, f, b.Pockets[f.Source], b.Pockets[f.Target]}, "ok"
}

func (t *Transfer) total() int { return t.Principal + t.Toll }

func (t *Transfer) Reserve(mandate, actor string) string {
	if t.Status != "draft" {
		return "conflict"
	}
	if t.today > t.Expiry {
		return "expired"
	}
	if t.route.Status != "active" || t.from.Status != "open" || t.to.Status != "open" {
		return "conflict"
	}
	if actor == t.Maker {
		return "separation"
	}
	if t.total() > t.from.Available() {
		return "funds"
	}
	if t.route.Limit-t.route.Exposure < t.Principal {
		return "limit"
	}
	t.from.Reserved += t.total()
	t.to.Incoming += t.Principal
	t.route.Exposure += t.Principal
	t.Mandate, t.Approver, t.Status = mandate, actor, "held"
	return "ok"
}

func (t *Transfer) unwind() {
	t.from.Reserved -= t.total()
	t.to.Incoming -= t.Principal
	t.route.Exposure -= t.Principal
}

func (t *Transfer) Approve(auth Authority) string {
	if t.Status != "held" {
		return "conflict"
	}
	code := auth.Sign(t.id, t.Mandate, t.from.Unit, t.Approver, "release", t.Principal)
	if code == "ok" {
		t.Status = "ready"
	}
	return code
}

func (t *Transfer) Cancel() string {
	switch t.Status {
	case "draft":
	case "held", "ready":
		t.unwind()
	default:
		return "conflict"
	}
	t.Status = "cancelled"
	return "ok"
}

func (t *Transfer) Submit() string {
	if t.Status != "ready" {
		return "conflict"
	}
	t.Status = "pending"
	return "ok"
}

func (t *Transfer) instruction() Instruction {
	return Instruction{t.route.Source, t.route.Target, t.from.Channel, t.Principal, t.Toll}
}

func (t *Transfer) Transmit(c Clearing) string {
	return t.deliver(c.Commit)
}

func (t *Transfer) Locate(c Clearing) string {
	return t.deliver(c.Find)
}

// Delivery by commitment and recovery by lookup share the same outcomes.
func (t *Transfer) deliver(send func(string, Instruction) string) string {
	if t.Status != "pending" {
		return "conflict"
	}
	switch code := send(t.id, t.instruction()); code {
	case "rejected":
		t.unwind()
		t.Status = "rejected"
	case "ok":
		t.Status = "sent"
	default:
		return code
	}
	return "ok"
}

func (t *Transfer) Settle() string {
	if t.Status != "sent" {
		return "conflict"
	}
	t.unwind()
	t.from.Cash -= t.total()
	t.to.Cash += t.Principal
	t.to.Blocked += t.Principal
	t.route.Tolls += t.Toll
	t.Status = "posted"
	return "ok"
}
