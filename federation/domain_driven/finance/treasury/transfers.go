package treasury

type stage string

const (
	draft     stage = "draft"
	held      stage = "held"
	ready     stage = "ready"
	cancelled stage = "cancelled"
	pending   stage = "pending"
	sent      stage = "sent"
	rejected  stage = "rejected"
	posted    stage = "posted"
	final     stage = "final"
	contested stage = "contested"
	recalling stage = "recalling"
	reversed  stage = "reversed"
)

type transfer struct {
	Facility                 string
	Principal, Toll, Expiry  int
	Maker, Mandate, Approver string
	Status                   stage
}

func (t *transfer) total() int { return t.Principal + t.Toll }

func (b *book) draft(id, facility string, amount, expiry int, maker string) string {
	if b.Transfers[id] != nil {
		return "duplicate"
	}
	r := b.Corridors[facility]
	if r == nil {
		return "missing"
	}
	if r.Status != "active" {
		return "conflict"
	}
	if !positive(amount) || expiry < b.Today || expiry > 365000 {
		return "invalid"
	}
	b.Transfers[id] = &transfer{Facility: facility, Principal: amount,
		Toll: r.quote(amount), Expiry: expiry, Maker: maker, Status: draft}
	return "ok"
}

// A movement brings together the live accounts of a transfer, without
// duplicating balances or the corridor's mutable terms in the wire record.
type movement struct {
	id string
	*transfer
	route          *corridor
	source, target *pocket
}

func (b *book) movement(id string) (movement, bool) {
	t := b.Transfers[id]
	if t == nil {
		return movement{}, false
	}
	r := b.Corridors[t.Facility]
	return movement{id, t, r, b.Pockets[r.Source], b.Pockets[r.Target]}, true
}

func (m movement) reserve(today int, mandate, approver string) string {
	if m.Status != draft {
		return "conflict"
	}
	if today > m.Expiry {
		return "expired"
	}
	if m.route.Status != "active" || m.source.Status != "open" || m.target.Status != "open" {
		return "conflict"
	}
	if approver == m.Maker {
		return "separation"
	}
	if m.total() > m.source.available() {
		return "funds"
	}
	if m.route.Exposure+m.Principal > m.route.Limit {
		return "limit"
	}

	m.source.Reserved += m.total()
	m.target.Incoming += m.Principal
	m.route.Exposure += m.Principal
	m.Mandate, m.Approver = mandate, approver
	m.Status = held
	return "ok"
}

func (m movement) releaseReservation() {
	m.source.Reserved -= m.total()
	m.target.Incoming -= m.Principal
	m.route.Exposure -= m.Principal
}

func (m movement) cancel() string {
	switch m.Status {
	case draft:
	case held, ready:
		m.releaseReservation()
	default:
		return "conflict"
	}
	m.Status = cancelled
	return "ok"
}

func (m movement) settle() string {
	if m.Status != sent {
		return "conflict"
	}
	m.releaseReservation()
	m.source.Cash -= m.total()
	m.target.Cash += m.Principal
	m.target.Blocked += m.Principal
	m.route.Tolls += m.Toll
	m.Status = posted
	return "ok"
}

func (t *transfer) transition(from, to stage) string {
	if t.Status != from {
		return "conflict"
	}
	t.Status = to
	return "ok"
}

func (t *transfer) checkRecipient(actor string) string {
	if t.Status != posted {
		return "conflict"
	}
	if actor == t.Maker || actor == t.Approver {
		return "separation"
	}
	return "ok"
}

func (t *transfer) dispute(actor string) string {
	if code := t.checkRecipient(actor); code != "ok" {
		return code
	}
	t.Status = contested
	return "ok"
}

type signatures interface {
	authorize(id, mandate, unit, actor, role string, amount int) string
}

func (m movement) approve(s signatures) string {
	if m.Status != held {
		return "conflict"
	}
	code := s.authorize(m.id, m.Mandate, m.source.Unit, m.Approver, "release", m.Principal)
	if code == "ok" {
		m.Status = ready
	}
	return code
}

func (m movement) accept(s signatures, mandate, actor string) string {
	if code := m.checkRecipient(actor); code != "ok" {
		return code
	}
	code := s.authorize("a/"+m.id, mandate, m.target.Unit, actor, "receive", m.Principal)
	if code == "ok" {
		m.target.Blocked -= m.Principal
		m.Status = final
	}
	return code
}
