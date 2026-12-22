// Package settlement owns the merchant's use cases and the ports they require.
package settlement

// Execute handles one serialized request. Presentation versions are external.
type Execute func(Command) Report

type Command struct {
	Op, ID, Key  string
	Units, Total int
}

type Report struct {
	Code        string
	Period, Net int
	Remaining   map[string]int
	Closed      map[int]int
	Credits     map[string]Credit
}

// Store provides a private working copy and stages its replacement.
type Store interface {
	Load() Ledger
	Save(Ledger)
}

type Bank interface {
	Send(key string, cents int) Reply
	Lookup(key string, cents int) Reply
}

type Reply int

const (
	Uncertain Reply = iota
	Confirmed
	Absent
	Mismatch
)
