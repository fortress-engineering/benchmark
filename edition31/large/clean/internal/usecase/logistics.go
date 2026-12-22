package usecase

func (b *Book) logistics(c Command) string {
	w := c.Work
	stock := &b.Spares
	_, listed := b.Prices[w.SKU]
	switch c.Op {
	case "depot":
		return stock.OpenSite(w.Key, w.Limit)
	case "pause":
		return stock.Pause(w.Key, w.Active)
	case "inbound":
		return stock.Receive(w.Key, w.To, w.SKU, w.Ref, listed, w.Units, w.Amount, w.Day, b.Day)
	case "isolate":
		return stock.Isolate(w.Key, w.Active)
	case "count":
		return stock.Count(w.Key, w.Units, w.Actor, b.Day)
	case "move":
		return stock.Transfer(w.Key, w.Ref, w.To, w.Units, b.Day)
	case "arrive":
		return stock.Arrive(w.Key, w.Ref)
	case "divert":
		return stock.Divert(w.Key)
	case "pick":
		warranty := b.Exchanges.View().Warranties[w.Ref]
		return stock.Pick(w.Key, w.Ref, w.From, warranty, b.Sales[warranty.Order], b.Day)
	case "releasepick":
		return stock.Release(w.Key)
	case "dispatch":
		pick := stock.View().Picks[w.Key]
		warranty := b.Exchanges.View().Warranties[pick.Warranty]
		return stock.Send(w.Key, warranty, b.Sales[warranty.Order], b.Day)
	case "rma":
		return stock.AuthorizeReturn(w.Key, w.Ref, b.Day)
	case "receiveback":
		return stock.Restore(w.Key)
	case "dispose":
		return stock.Dispose(w.Key, w.Active, b.Day)
	case "recall":
		return stock.Recall(w.Key, w.Ref)
	case "policy":
		return stock.SetPolicy(w.Key, w.From, w.SKU, listed, w.Units, w.Limit)
	case "forecast":
		return stock.Forecast(w.Key, w.Day, b.Day)
	}
	return "unknown_operation"
}
