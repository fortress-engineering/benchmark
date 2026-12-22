package usecase

func (b *Book) administration(c Command) string {
	w := c.Work
	admin := w.Role == "admin" && w.Actor != ""
	access := &b.Office.Access
	switch c.Op {
	case "delegate":
		return access.Delegate(w.Key, w.Ref, w.Actor, w.To, w.Day, b.Day)
	case "rescind":
		return access.Rescind(w.Key, w.Actor, admin)
	}
	if !admin {
		return "forbidden"
	}
	switch c.Op {
	case "grant":
		if _, exists := b.Spares.View().Depots[w.From]; !exists {
			return "missing"
		}
		return access.Grant(w.Key, w.From, w.Ref, w.To, w.Actor, w.Day, b.Day)
	case "vendor":
		return b.Office.Purchasing.SetVendor(w.Key, w.Limit, w.Day)
	case "blacklist":
		return b.Office.Purchasing.Freeze(w.Key, w.Active)
	}
	return "unknown_operation"
}

// A referenced object's site comes from the stored record. Check the
// operator's site grant before revealing whether the transition is valid.
func (b *Book) authorized(actor, site, job string) bool {
	return b.Office.Access.Allows(actor, site, job, b.Day)
}
