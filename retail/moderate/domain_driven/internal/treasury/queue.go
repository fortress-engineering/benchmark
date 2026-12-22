package treasury

type Message struct {
	Batch, Status, Owner, Remote string
	Due, Until, Attempts         int
}

func (r *Register) MessageSite(key string) (string, bool) {
	m, ok := r.messages[key]
	return r.batches[m.Batch].Site, ok
}

func (r *Register) Enqueue(key, batch string, today int) string {
	b := r.batches[batch]
	if b.Status != "sealed" {
		return "conflict"
	}
	if key == "" {
		return "invalid"
	}
	if _, used := r.messages[key]; used {
		return "duplicate"
	}
	b.Status = "queued"
	r.batches[batch] = b
	r.messages[key] = Message{Batch: batch, Status: "ready", Due: today}
	return "ok"
}

func (r *Register) Lease(key, broker string, today int) string {
	m := r.messages[key]
	if m.Status != "ready" {
		return "conflict"
	}
	if today < m.Due {
		return "early"
	}
	m.Owner, m.Until, m.Status = broker, today+2, "leased"
	m.Attempts++
	r.messages[key] = m
	return "ok"
}

func (m *Message) failed(today int) {
	m.Owner, m.Until = "", 0
	m.Due = today + m.Attempts
	m.Status = "ready"
	if m.Attempts%3 == 0 {
		m.Status = "dead"
	}
}

func (r *Register) Respond(key, actor, remote string, attempt, today int, accepted bool) string {
	m := r.messages[key]
	if m.Status != "leased" {
		return "conflict"
	}
	if m.Owner != actor {
		return "forbidden"
	}
	if attempt != m.Attempts {
		return "stale"
	}
	if today >= m.Until {
		return "expired"
	}
	if accepted {
		if remote == "" {
			return "invalid"
		}
		for _, other := range r.messages {
			if other.Remote == remote {
				return "duplicate"
			}
		}
		m.Owner, m.Until, m.Remote, m.Status = "", 0, remote, "delivered"
		b := r.batches[m.Batch]
		b.Status = "exported"
		r.batches[m.Batch] = b
	} else {
		m.failed(today)
	}
	r.messages[key] = m
	return "ok"
}

func (r *Register) Reap(key string, today int) string {
	m := r.messages[key]
	if m.Status != "leased" {
		return "conflict"
	}
	if today < m.Until {
		return "early"
	}
	m.failed(today)
	r.messages[key] = m
	return "ok"
}

func (r *Register) Replay(key, actor string, today int) string {
	m := r.messages[key]
	if m.Status != "dead" {
		return "conflict"
	}
	if actor == r.batches[m.Batch].Clerk {
		return "forbidden"
	}
	m.Status, m.Due = "ready", today
	r.messages[key] = m
	return "ok"
}
