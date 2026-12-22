package shop

import "orders/internal/trade"

func (s *Store) queue(w trade.Input) string {
	b, ok := s.Batches[w.Ref]
	if !ok {
		return "missing"
	}
	if !s.allowed(w.Actor, b.Site, "broker") {
		return "forbidden"
	}
	if b.Status != "sealed" {
		return "conflict"
	}
	if w.Key == "" {
		return "invalid"
	}
	if _, ok := s.Messages[w.Key]; ok {
		return "duplicate"
	}
	if s.Messages == nil {
		s.Messages = map[string]trade.Message{}
	}
	s.Messages[w.Key] = trade.Message{Status: "ready", Batch: w.Ref, Due: s.Day}
	b.Status = "queued"
	s.Batches[w.Ref] = b
	return "ok"
}

func (s *Store) transport(op string, w trade.Input) string {
	m, ok := s.Messages[w.Key]
	if !ok {
		return "missing"
	}
	batch := s.Batches[m.Batch]
	role := "broker"
	if op == "replay" {
		role = "auditor"
	}
	if !s.allowed(w.Actor, batch.Site, role) {
		return "forbidden"
	}
	switch op {
	case "lease":
		if m.Status != "ready" {
			return "conflict"
		}
		if s.Day < m.Due {
			return "early"
		}
		m.Status, m.Until, m.Owner = "leased", s.Day+2, w.Actor
		m.Attempts++
	case "replay":
		if m.Status != "dead" {
			return "conflict"
		}
		if batch.Clerk == w.Actor {
			return "forbidden"
		}
		m.Status, m.Due = "ready", s.Day
	default:
		if m.Status != "leased" {
			return "conflict"
		}
		if op == "reap" {
			if s.Day < m.Until {
				return "early"
			}
		} else {
			if m.Owner != w.Actor {
				return "forbidden"
			}
			if m.Attempts != w.Version {
				return "stale"
			}
			if s.Day >= m.Until {
				return "expired"
			}
		}
		m.Owner, m.Until = "", 0
		if op == "ack" {
			if w.Ref == "" {
				return "invalid"
			}
			for _, prior := range s.Messages {
				if prior.Remote == w.Ref {
					return "duplicate"
				}
			}
			m.Status, m.Remote = "delivered", w.Ref
			batch.Status = "exported"
			s.Batches[m.Batch] = batch
		} else {
			m.Due, m.Status = s.Day+m.Attempts, "ready"
			if m.Attempts%3 == 0 {
				m.Status = "dead"
			}
		}
	}
	s.Messages[w.Key] = m
	return "ok"
}
