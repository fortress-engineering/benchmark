package core

import "orders/internal/trade"

type ExportQueue interface {
	SaveMessage(string, trade.Message)
	PublishStatus(string, trade.Message, trade.Batch)
}

func exportBatch(out ExportQueue, op string, w trade.Input, d State) string {
	if op == "enqueue" {
		b, ok := d.Batches[w.Ref]
		if !ok {
			return "missing"
		}
		if !authorized(d, w.Actor, b.Site, "broker") {
			return "forbidden"
		}
		if b.Status != "sealed" {
			return "conflict"
		}
		if code := fresh(d.Messages, w.Key); code != "" {
			return code
		}
		b.Status = "queued"
		out.PublishStatus(w.Key, trade.Message{Batch: w.Ref, Status: "ready", Due: d.Day}, b)
		return "ok"
	}
	m, found := d.Messages[w.Key]
	if !found {
		return "missing"
	}
	b := d.Batches[m.Batch]
	job := "broker"
	if op == "replay" {
		job = "auditor"
	}
	if !authorized(d, w.Actor, b.Site, job) {
		return "forbidden"
	}
	switch op {
	case "replay":
		if m.Status != "dead" {
			return "conflict"
		}
		if w.Actor == b.Clerk {
			return "forbidden"
		}
		m.Status, m.Due = "ready", d.Day
	case "lease":
		if m.Status != "ready" {
			return "conflict"
		}
		if d.Day < m.Due {
			return "early"
		}
		m.Status, m.Owner, m.Until = "leased", w.Actor, d.Day+2
		m.Attempts++
	case "ack", "nack", "reap":
		if m.Status != "leased" {
			return "conflict"
		}
		if op == "reap" {
			if d.Day < m.Until {
				return "early"
			}
		} else {
			if w.Actor != m.Owner {
				return "forbidden"
			}
			if w.Version != m.Attempts {
				return "stale"
			}
			if d.Day >= m.Until {
				return "expired"
			}
		}
		m.Owner, m.Until = "", 0
		if op == "ack" {
			if w.Ref == "" {
				return "invalid"
			}
			for _, prev := range d.Messages {
				if prev.Remote == w.Ref {
					return "duplicate"
				}
			}
			m.Status, m.Remote = "delivered", w.Ref
			b.Status = "exported"
			out.PublishStatus(w.Key, m, b)
			return "ok"
		}
		m.Due, m.Status = d.Day+m.Attempts, "ready"
		if m.Attempts%3 == 0 {
			m.Status = "dead"
		}
	}
	out.SaveMessage(w.Key, m)
	return "ok"
}
