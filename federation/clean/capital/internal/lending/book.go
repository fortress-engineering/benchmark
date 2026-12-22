// Package lending owns the credit book and the rules for valuing it.
package lending

type Terms struct {
	Limit, Margin, Fee int64
}

func (t Terms) Valid() bool {
	return Positive(t.Limit) && t.Margin >= 1 && t.Margin <= 9000 && t.Fee >= 0 && t.Fee <= 100
}

func Positive(amount int64) bool { return amount > 0 && amount <= 1000000 }

type Facility struct {
	Unit, Company, Underwriter, Status string
	Terms
}

type Sublimit struct {
	Facility, Buyer string
	Cap             int64
}

type Book struct {
	Today      int
	Facilities map[string]*Facility
	Sublimits  map[string]*Sublimit
	Loans      map[string]*Loan
	Recoveries map[string]*Recovery
}

func NewBook() *Book {
	return &Book{
		Today: 1, Facilities: map[string]*Facility{}, Sublimits: map[string]*Sublimit{},
		Loans: map[string]*Loan{}, Recoveries: map[string]*Recovery{},
	}
}

// Commitments are derived from loan balances. A draw replaces its reservation
// on funding and subsequent principal reductions free both limits together.
func (b *Book) Committed(facility, sublimit string) (total, buyer int64) {
	for _, l := range b.Loans {
		if b.Sublimits[l.Sublimit].Facility != facility {
			continue
		}
		amount := l.Balance.Principal
		if l.Status == "approved" {
			amount = l.Principal
		}
		total += amount
		if l.Sublimit == sublimit {
			buyer += amount
		}
	}
	return
}

func (b *Book) Pledged(invoice string) bool {
	for _, l := range b.Loans {
		if l.Invoice == invoice && l.Status != "withdrawn" && l.Status != "declined" {
			return true
		}
	}
	return false
}

func (b *Book) Used(wire string) bool {
	for _, l := range b.Loans {
		if l.Wire == wire {
			return true
		}
	}
	for _, r := range b.Recoveries {
		if r.Wire == wire {
			return true
		}
	}
	return false
}
