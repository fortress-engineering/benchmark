package commerce

func (d *Desk) treasury(c Command) string {
	w, r := c.Work, d.exports
	switch c.Op {
	case "audit":
		if !d.allowed(w.Actor, w.From, "auditor") {
			return "forbidden"
		}
		return d.audit(w.Key, w.From)
	case "batch":
		if !d.allowed(w.Actor, w.From, "cashier") {
			return "forbidden"
		}
		return r.Start(w.Key, w.From, w.Actor)
	case "attach", "detach", "certify", "enqueue":
		batch, job := w.Key, "cashier"
		if c.Op == "enqueue" {
			batch, job = w.Ref, "broker"
		}
		if c.Op == "certify" {
			job = "auditor"
		}
		site, exists := r.BatchSite(batch)
		if !exists {
			return "missing"
		}
		if !d.allowed(w.Actor, site, job) {
			return "forbidden"
		}
		switch c.Op {
		case "certify":
			return r.Certify(batch, w.Actor, w.Amount)
		case "enqueue":
			return r.Enqueue(w.Key, batch, d.day)
		default:
			return r.Amend(batch, w.Actor, w.Ref, c.Op == "attach", d.books.StatementValue)
		}
	}

	site, exists := r.MessageSite(w.Key)
	if !exists {
		return "missing"
	}
	if c.Op == "replay" {
		if !d.allowed(w.Actor, site, "auditor") {
			return "forbidden"
		}
		return r.Replay(w.Key, w.Actor, d.day)
	}
	if !d.allowed(w.Actor, site, "broker") {
		return "forbidden"
	}
	switch c.Op {
	case "lease":
		return r.Lease(w.Key, w.Actor, d.day)
	case "reap":
		return r.Reap(w.Key, d.day)
	default:
		return r.Respond(w.Key, w.Actor, w.Ref, w.Version, d.day, c.Op == "ack")
	}
}
