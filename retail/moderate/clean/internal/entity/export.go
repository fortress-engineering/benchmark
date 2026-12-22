package entity

import "orders/internal/trade"

func (t Treasury) Lease(key, actor string, today int) string {
	m := t.messages[key]
	if m.Status != "ready" {
		return "conflict"
	}
	if today < m.Due {
		return "early"
	}
	m.Status, m.Owner, m.Until = "leased", actor, today+2
	m.Attempts++
	t.messages[key] = m
	return "ok"
}

// Both explicit failures and lost leases count toward the same retry limit.
// Attempts remains a fencing token even across an auditor's replay.
func failedAttempt(m trade.Message, today int) trade.Message {
	m.Owner, m.Until = "", 0
	m.Due = today + m.Attempts
	m.Status = "ready"
	if m.Attempts%3 == 0 {
		m.Status = "dead"
	}
	return m
}

func (t Treasury) Respond(key, actor, remote string, success bool, version, today int) string {
	m := t.messages[key]
	if m.Status != "leased" {
		return "conflict"
	}
	if actor != m.Owner {
		return "forbidden"
	}
	if version != m.Attempts {
		return "stale"
	}
	if today >= m.Until {
		return "expired"
	}
	if !success {
		t.messages[key] = failedAttempt(m, today)
		return "ok"
	}
	if remote == "" {
		return "invalid"
	}
	for _, other := range t.messages {
		if other.Remote == remote {
			return "duplicate"
		}
	}
	m.Owner, m.Until = "", 0
	m.Remote, m.Status = remote, "delivered"
	b := t.batches[m.Batch]
	b.Status = "exported"
	t.messages[key], t.batches[m.Batch] = m, b
	return "ok"
}

func (t Treasury) Reap(key string, today int) string {
	m := t.messages[key]
	if m.Status != "leased" {
		return "conflict"
	}
	if today < m.Until {
		return "early"
	}
	t.messages[key] = failedAttempt(m, today)
	return "ok"
}

func (t Treasury) Replay(key, actor string, today int) string {
	m := t.messages[key]
	if m.Status != "dead" {
		return "conflict"
	}
	if t.batches[m.Batch].Clerk == actor {
		return "forbidden"
	}
	m.Status, m.Due = "ready", today
	t.messages[key] = m
	return "ok"
}
