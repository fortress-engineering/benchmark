// Package settlement owns obligations, their posting periods and the running balance.
package settlement

import "errors"

type obligation struct {
	Cents, Posted, Reversed int
}

// Periods start at one. The two posting dates fully determine payment status.
func (o obligation) Status() string {
	switch {
	case o.Reversed != 0:
		return "reversed"
	case o.Posted != 0:
		return "settled"
	default:
		return "pending"
	}
}

type Book struct {
	Period, Net int
	Closed      map[int]int
	Obligations map[string]obligation
}

func NewBook() Book {
	return Book{
		Period:      1,
		Closed:      make(map[int]int),
		Obligations: make(map[string]obligation),
	}
}

func (b *Book) Recognize(key string, cents int) {
	if _, exists := b.Obligations[key]; exists || cents <= 0 {
		panic("invalid new obligation")
	}
	b.Obligations[key] = obligation{Cents: cents}
}

// Confirm returns nil only with evidence of payment for this key and amount.
type Confirm func(key string, cents int) error

func (b *Book) Post(key string, confirm Confirm) error {
	debt, exists := b.Obligations[key]
	if !exists {
		return errors.New("missing")
	}
	if debt.Posted != 0 {
		return nil
	}
	if err := confirm(key, debt.Cents); err != nil {
		return err
	}
	debt.Posted = b.Period
	b.Obligations[key] = debt
	b.Net += debt.Cents
	return nil
}

func (b *Book) Reverse(key string) error {
	debt, exists := b.Obligations[key]
	if !exists {
		return errors.New("missing")
	}
	if debt.Posted == 0 || debt.Reversed != 0 {
		return errors.New("conflict")
	}
	debt.Reversed = b.Period
	b.Obligations[key] = debt
	b.Net -= debt.Cents
	return nil
}

func (b *Book) Close() {
	b.Closed[b.Period] = b.Net
	b.Period++
}
