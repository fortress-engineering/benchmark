package usecase

func (b *Book) procure(c Command) string {
	if c.Actor == "" {
		return "forbidden"
	}
	if c.Op == "purchase" {
		if c.Role != "buyer" {
			return "forbidden"
		}
		if _, ok := b.Prices[c.SKU]; !ok {
			return "unknown_product"
		}
		return b.Inbound.Open(c.PO, c.Actor, c.SKU, c.Supplier, c.Units, c.Price)
	}
	if _, ok := b.Inbound.View().Purchases[c.PO]; !ok {
		return "unknown_purchase"
	}
	switch c.Op {
	case "authorize", "void":
		if c.Role == "manager" {
			return b.Inbound.Approve(c.PO, c.Actor, c.Op == "void")
		}
	case "receive":
		if c.Role == "receiving" {
			return b.Inbound.Deliver(c.PO, c.Actor, c.Lot, c.Units)
		}
	case "grade":
		if c.Role == "quality" {
			return b.Inbound.Grade(c.PO, c.Actor, c.Lot, c.Units, func(sku string, n int) bool {
				return b.process(Command{Op: "restock", SKU: sku, Units: n}) == "ok"
			})
		}
	case "invoice":
		if c.Role == "payables" {
			return b.Inbound.Match(c.PO, c.Bill, c.Amount)
		}
	case "settle":
		if c.Role == "treasury" {
			return b.Inbound.Settle(c.PO, c.Actor)
		}
	}
	return "forbidden"
}
