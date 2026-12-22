package usecase

func (b *Book) treasury(c Command) string {
	w := c.Work
	desk := &b.Office.Treasury
	switch c.Op {
	case "batch":
		if !b.authorized(w.Actor, w.From, "cashier") {
			return "forbidden"
		}
		return desk.Open(w.Key, w.From, w.Actor)
	case "audit":
		if !b.authorized(w.Actor, w.From, "auditor") {
			return "forbidden"
		}
		return b.Office.Audit(w.Key, w.From, b.Day, b.Spares, b.Billing)
	case "attach", "detach", "certify", "enqueue":
		ref, role := w.Key, "cashier"
		if c.Op == "enqueue" {
			ref, role = w.Ref, "broker"
		}
		if c.Op == "certify" {
			role = "auditor"
		}
		batch, found := b.Office.View().Batches[ref]
		if !found {
			return "missing"
		}
		if !b.authorized(w.Actor, batch.Site, role) {
			return "forbidden"
		}
		switch c.Op {
		case "enqueue":
			return desk.Enqueue(w.Key, ref, b.Day)
		case "certify":
			return desk.Certify(ref, w.Actor, w.Amount)
		default:
			return desk.Change(ref, w.Actor, w.Ref, c.Op == "attach", b.Billing)
		}
	}
	records := b.Office.View()
	msg, found := records.Messages[w.Key]
	if !found {
		return "missing"
	}
	role := "broker"
	if c.Op == "replay" {
		role = "auditor"
	}
	if !b.authorized(w.Actor, records.Batches[msg.Batch].Site, role) {
		return "forbidden"
	}
	switch c.Op {
	case "lease":
		return desk.Lease(w.Key, w.Actor, b.Day)
	case "ack", "nack":
		return desk.Respond(w.Key, w.Actor, w.Ref, c.Op == "ack", w.Version, b.Day)
	case "reap":
		return desk.Reap(w.Key, b.Day)
	case "replay":
		return desk.Replay(w.Key, w.Actor, b.Day)
	}
	return "unknown_operation"
}
