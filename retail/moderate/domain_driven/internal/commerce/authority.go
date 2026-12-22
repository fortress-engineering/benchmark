package commerce

func (d *Desk) authority(c Command) string {
	w := c.Work
	switch c.Op {
	case "grant":
		if w.Role != "admin" || w.Actor == "" {
			return "forbidden"
		}
		if !d.spares.HasDepot(w.From) {
			return "missing"
		}
		return d.mandates.Grant(w.Key, w.From, w.Actor, w.To, w.Ref, w.Day, d.day)
	case "delegate":
		return d.mandates.Delegate(w.Key, w.Ref, w.Actor, w.To, w.Day, d.day)
	default:
		return d.mandates.Rescind(w.Key, w.Actor, w.Role == "admin")
	}
}

func (d *Desk) allowed(actor, site, job string) bool {
	return d.mandates.Allows(actor, site, job, d.day)
}
