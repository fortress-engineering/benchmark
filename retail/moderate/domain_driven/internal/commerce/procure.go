package commerce

func (d *Desk) procure(c Command) string {
	if c.Actor == "" {
		return "forbidden"
	}
	if c.Op == "purchase" {
		if c.Role != "buyer" {
			return "forbidden"
		}
		if d.stock[c.SKU] == nil {
			return "unknown_product"
		}
		return d.purchases.Request(c.PO, c.Actor, c.Supplier, c.SKU, c.Units, c.Price)
	}
	po := d.purchases.Find(c.PO)
	if po == nil {
		return "unknown_purchase"
	}
	switch c.Role {
	case "manager":
		if c.Op == "void" || c.Op == "authorize" {
			return po.Authorize(c.Actor, c.Op == "void")
		}
	case "receiving":
		if c.Op == "receive" {
			return d.purchases.Unload(po, c.Lot, c.Actor, c.Units)
		}
	case "quality":
		if c.Op == "grade" {
			return po.Grade(c.Lot, c.Actor, c.Units, d.stock[po.SKU()].Receive)
		}
	case "payables":
		if c.Op == "invoice" {
			return d.purchases.Reconcile(po, c.Bill, c.Amount)
		}
	case "treasury":
		if c.Op == "settle" {
			return po.Pay(c.Actor)
		}
	}
	return "forbidden"
}
