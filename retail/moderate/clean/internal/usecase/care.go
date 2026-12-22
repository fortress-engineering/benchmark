package usecase

func (i Interactor) support(b *Book, c Command) string {
	switch c.Op {
	case "claim":
		sale, ok := b.Sales[c.ID]
		if !ok {
			return "unknown_order"
		}
		_, managed := b.Manifest.View().Routes[c.ID]
		name := i.Gateway.Currency(c.Locale, c.Currency)
		return b.Awards.Reserve(sale, managed, c.ID, c.Case, c.Actor, name, c.Points, b.Day, b.Network.Allowance(b.Manifest.View().Routes, c.ID, b.Awards.Records()))
	case "redeem":
		return b.Awards.Redeem(c.Case, c.Actor)
	default:
		return b.Awards.Decide(c.Case, c.Actor, c.Role, b.Day, c.Op == "approve", b.Network.Managed(b.Manifest.View().Routes[b.Awards.Records()[c.Case].ID].Country))
	}
}
