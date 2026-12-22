package commerce

func (d *Desk) fabricate(c Command) string {
	w, shop := c.Work, d.shop
	switch c.Op {
	case "component", "removecomponent":
		if w.Role != "engineer" || w.Actor == "" {
			return "forbidden"
		}
		if c.Op == "removecomponent" {
			return shop.Design().Remove(w.Key)
		}
		if d.stock[w.SKU] == nil || d.stock[w.Ref] == nil {
			return "missing"
		}
		return shop.Design().Add(w.Key, w.SKU, w.Ref, w.Units)
	case "plan":
		if !d.allowed(w.Actor, w.From, "planner") {
			return "forbidden"
		}
		return shop.Schedule(w.From, w.Key, w.SKU, w.Actor, w.Units, w.Day, d.day, d.stock[w.SKU] != nil)
	case "tracebatch":
		return shop.Trace(w.Key, w.Ref)
	}

	site, exists := shop.Site(w.Key)
	if !exists {
		return "missing"
	}
	if c.Op == "abortjob" {
		if !d.allowed(w.Actor, site, "planner") {
			return "forbidden"
		}
		return shop.Abort(w.Key)
	}
	if !d.allowed(w.Actor, site, "foreman") {
		return "forbidden"
	}
	if c.Op == "startjob" {
		return shop.Start(w.Key, w.Actor, d.day)
	}
	return shop.Complete(w.Key, w.Actor, w.Ref, w.Amount, w.Day, d.day)
}
