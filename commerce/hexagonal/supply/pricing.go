package supply

type Amounts struct{ Gross, Tax int }

func priceLot(price, units, basisPoints int) Amounts {
	net := price * units
	tax := (net*basisPoints + 5000) / 10000
	return Amounts{Gross: net + tax, Tax: tax}
}

// Allocate from the rounded award, never by rerounding each shipment.
// Separating whole cents per unit keeps the product bounded by units².
func (p *Purchase) allocation(units int) Amounts {
	whole, remainder := p.Tax/p.Units, p.Tax%p.Units
	before := remainder * p.Planned / p.Units
	after := remainder * (p.Planned + units) / p.Units
	tax := whole*units + after - before
	return Amounts{Gross: p.Price*units + tax, Tax: tax}
}
