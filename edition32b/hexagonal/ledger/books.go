// Package ledger owns corporate accounting for one merchant network.
package ledger

type Books struct {
	Period        int
	Accounts      map[string]*Account
	Centers       map[string]*Center
	Mandates      map[string]*Mandate
	Journals      map[string]*Journal
	Lines         map[string]*Line
	WeightIDs     map[string]bool
	Templates     map[string]map[string]int
	Distributions map[string]map[string]int
	Statements    map[int]Income
}

func New() *Books {
	return &Books{
		Period:        1,
		Accounts:      make(map[string]*Account),
		Centers:       make(map[string]*Center),
		Mandates:      make(map[string]*Mandate),
		Journals:      make(map[string]*Journal),
		Lines:         make(map[string]*Line),
		WeightIDs:     make(map[string]bool),
		Templates:     make(map[string]map[string]int),
		Distributions: make(map[string]map[string]int),
		Statements:    make(map[int]Income),
	}
}

const maxAmount = 1_000_000_000_000

func signed(n int) bool { return n != 0 && n >= -maxAmount && n <= maxAmount }
