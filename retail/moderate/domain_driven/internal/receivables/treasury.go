package receivables

// StatementValue uses the original deposit conversion, even if all
// available cash has been allocated or the current rate has changed.
func (b *Book) StatementValue(key string) (int, bool) {
	receipt, found := b.records.Statements[key]
	r := b.records.Receipts[receipt]
	return convert(r.Amount, r.Rate), found
}

func (b *Book) Debt() int {
	total := 0
	for _, p := range b.records.Journal {
		total += p.Debtors
	}
	return total
}
