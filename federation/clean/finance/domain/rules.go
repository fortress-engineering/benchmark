// Package domain holds the business rules for delegated authority and settlement.
package domain

// Failure is empty on success. Policy failures are stable across adapters.
type Failure string

const (
	Missing    Failure = "missing"
	Conflict   Failure = "conflict"
	Duplicate  Failure = "duplicate"
	Invalid    Failure = "invalid"
	Separation Failure = "separation"
)

func Positive(amount int) bool { return amount >= 1 && amount <= 1000000 }

func ValidThrough(today, expiry int) bool { return today <= expiry && expiry <= 365000 }

func Advance(today *int, date int) Failure {
	if date <= *today {
		return "stale"
	}
	if date > 365000 {
		return Invalid
	}
	*today = date
	return ""
}

func Transition(status *string, from, to string) Failure {
	if *status != from {
		return Conflict
	}
	*status = to
	return ""
}
