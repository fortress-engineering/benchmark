package usecase

func (b *Book) fabrication(c Command) string {
	w := c.Work
	shop := &b.Office.Workshop
	_, listed := b.Prices[w.SKU]
	switch c.Op {
	case "component", "removecomponent":
		if w.Role != "engineer" || w.Actor == "" {
			return "forbidden"
		}
		if c.Op == "removecomponent" {
			return shop.Remove(w.Key)
		}
		if _, found := b.Prices[w.Ref]; !found || !listed {
			return "missing"
		}
		return shop.Add(w.Key, w.SKU, w.Ref, w.Units)
	case "tracebatch":
		return shop.Trace(w.Key, w.Ref, b.Spares)
	case "plan":
		if !b.authorized(w.Actor, w.From, "planner") {
			return "forbidden"
		}
		return shop.Plan(w.Key, w.From, w.SKU, w.Actor, listed, w.Units, w.Day, b.Day, b.Spares)
	}
	job, ok := b.Office.View().Jobs[w.Key]
	if !ok {
		return "missing"
	}
	role := "foreman"
	if c.Op == "abortjob" {
		role = "planner"
	}
	if !b.authorized(w.Actor, job.Site, role) {
		return "forbidden"
	}
	switch c.Op {
	case "startjob":
		return shop.Start(w.Key, w.Actor, b.Day, b.Spares)
	case "abortjob":
		return shop.Abort(w.Key, b.Spares)
	case "complete":
		return shop.Complete(w.Key, w.Actor, w.Ref, w.Amount, w.Day, b.Day, b.Spares)
	}
	return "unknown_operation"
}
