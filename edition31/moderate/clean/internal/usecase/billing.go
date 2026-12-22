package usecase

// Billing uses the same account, shipment and day as checkout. Cash
// collection and credit control remain available after a buyer leaves.
func (b *Book) billing(c Command) string {
	w := c.Work
	ledger := &b.Billing
	switch c.Op {
	case "terms":
		if !b.Accounts[w.Customer] {
			return "inactive"
		}
		return ledger.SetTerms(w.Customer, w.Currency, w.Limit, w.Day, w.Rate)
	case "suspend":
		return ledger.Suspend(w.Customer, w.Active)
	case "rate":
		return ledger.SetRate(w.Currency, w.Rate)
	case "offer":
		sale, found := b.Sales[w.ID]
		if !found {
			return "missing"
		}
		return ledger.Quote(w.Key, w.Customer, w.ID, sale, w.Amount, w.Day, w.Rate, b.Day)
	case "revoke":
		return ledger.Revoke(w.Key)
	case "bill":
		q := ledger.View().Offers[w.Key]
		return ledger.Bill(w.Key, b.Day, b.Accounts[q.Customer], b.Sales[q.Order])
	case "deposit":
		return ledger.Deposit(w.Key, w.Customer, w.Amount, b.Day)
	case "match":
		return ledger.Apply(w.Key, w.Ref, w.From, w.Amount, b.Day)
	case "unmatch":
		return ledger.Reverse(w.Key, b.Day)
	case "dispute":
		return ledger.Dispute(w.Key, w.Active)
	case "chase":
		return ledger.Remind(w.Key, b.Day)
	case "forgive":
		return ledger.WriteOff(w.Key, b.Day, w.Role == "manager" && w.Actor != "")
	case "statement":
		return ledger.Reconcile(w.Key, w.Ref, w.Amount)
	case "closebooks":
		return ledger.Close(w.Day, b.Day)
	}
	return "unknown_operation"
}
