package treasury

// Once drafted the principal and toll never change. Endpoints and channel
// come from immutable routing facts, even when the facility has stopped.
type instruction struct {
	ID, Source, Target, Channel string
	Principal, Toll             int
}

func (m movement) instruction() instruction {
	return instruction{m.id, m.route.Source, m.route.Target, m.source.Channel, m.Principal, m.Toll}
}

type clearingHouse interface {
	commit(instruction) string
	find(instruction) string
	reverse(instruction) string
	record(instruction) (status, code string)
}

func (m movement) clear(send func(instruction) string) string {
	if m.Status != pending {
		return "conflict"
	}
	switch code := send(m.instruction()); code {
	case "ok":
		m.Status = sent
	case "rejected":
		m.releaseReservation()
		m.Status = rejected
	default:
		return code
	}
	return "ok"
}

func (m movement) compensate(house clearingHouse) string {
	if m.Status != recalling {
		return "conflict"
	}
	if code := house.reverse(m.instruction()); code != "ok" {
		return code
	}
	m.target.Cash -= m.Principal
	m.target.Blocked -= m.Principal
	m.source.Cash += m.Principal
	m.Status = reversed
	return "ok"
}

func (s stage) agreesWith(status string) bool {
	switch status {
	case "committed":
		return s == pending || s == sent || s == posted || s == final || s == contested || s == recalling
	case "reversed":
		return s == recalling || s == reversed
	case "rejected":
		return s == pending || s == rejected
	}
	return false
}

func (m movement) reconcile(house clearingHouse) (status, code string) {
	status, code = house.record(m.instruction())
	if code == "missing" {
		switch m.Status {
		case draft, held, ready, pending, cancelled:
			return "absent", "ok"
		}
		return "", "mismatch"
	}
	if code != "ok" {
		return "", code
	}
	if !m.Status.agreesWith(status) {
		return "", "mismatch"
	}
	return status, "ok"
}
