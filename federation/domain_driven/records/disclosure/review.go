package disclosure

// Ticket issue dates double as the immutable use ledger. Repeated reads
// of a ticket therefore never consume additional views.
type request struct {
	Recipient, Kind, Status string
	Expiry, Views           int
	Tickets                 map[string]int
}

func (r *request) reject(actor, custodian string) string {
	if r.Status != "requested" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	r.Status = "rejected"
	return ""
}

func (r *request) review(actor, custodian string, today int) string {
	if r.Status != "requested" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	if today > r.Expiry {
		return "expired"
	}
	r.Status = "reviewed"
	return ""
}

func (r *request) sign(actor, custodian string, today int, authorize func(int) string) string {
	if r.Status != "reviewed" {
		return "conflict"
	}
	if today > r.Expiry {
		return "expired"
	}
	if actor == r.Recipient || actor == custodian {
		return "separation"
	}
	if err := authorize(r.Views); err != "" {
		return err
	}
	r.Status = "active"
	return ""
}

func (r *request) revoke(actor, custodian string) string {
	if r.Status != "active" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	r.Status = "revoked"
	return ""
}

func (r *request) expire(today int) string {
	switch r.Status {
	case "requested", "reviewed", "active":
	default:
		return "conflict"
	}
	if today <= r.Expiry {
		return "early"
	}
	r.Status = "expired"
	return ""
}

func (r *request) issue(id, actor string, today int) string {
	if r.Status != "active" {
		return "conflict"
	}
	if r.Recipient != actor {
		return "denied"
	}
	if today > r.Expiry {
		return "expired"
	}
	r.Tickets[id] = today
	if len(r.Tickets) == r.Views {
		r.Status = "spent"
	}
	return ""
}

func (r *request) allowRead(ticket, actor string, today int) string {
	if actor != r.Recipient {
		return "denied"
	}
	if today != r.Tickets[ticket] {
		return "expired"
	}
	if r.Status != "active" && r.Status != "spent" {
		return "conflict"
	}
	return ""
}
