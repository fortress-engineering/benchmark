package main

type invoiceAging struct {
	current, days1to30, days31to60, older, disputed int
}

func (a invoiceAging) arrears() int {
	return a.days1to30 + a.days31to60 + a.older
}

// Compute all vendors in one pass for a competitive ranking. Even during
// a dispute the liability is the allocation, never the submitted amount.
func (s *supplyState) aging() map[string]invoiceAging {
	totals := make(map[string]invoiceAging)
	for _, i := range s.Invoices {
		if i.Status == "paid" {
			continue
		}
		d := s.Consignments[i.Consignment]
		vendorID := s.Purchases[d.Purchase].Vendor
		a := totals[vendorID]
		age := s.Today - i.Due
		switch {
		case age <= 0:
			a.current += d.Gross
		case age <= 30:
			a.days1to30 += d.Gross
		case age <= 60:
			a.days31to60 += d.Gross
		default:
			a.older += d.Gross
		}
		if i.Status == "disputed" {
			a.disputed += d.Gross
		}
		totals[vendorID] = a
	}
	return totals
}
