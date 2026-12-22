package usecase

// Use the recorded shipment on every follow-up. Only issuance accepts
// a caller-supplied order ID.
func (b *Book) exchange(c Command) string {
	w := c.Work
	switch c.Op {
	case "warrant":
		sale, ok := b.Sales[w.ID]
		if !ok {
			return "missing"
		}
		return b.Exchanges.Issue(w.Key, w.ID, w.Actor, sale, w.Units, w.Day, b.Day)
	case "withdraw":
		return b.Exchanges.Withdraw(w.Key)
	}
	sale := b.Sales[b.Exchanges.View().Warranties[w.Key].Order]
	if c.Op == "validate" {
		return b.Exchanges.Validate(w.Key, w.Actor, sale, b.Day)
	}
	return b.Exchanges.Replace(w.Key, w.Units, sale)
}
