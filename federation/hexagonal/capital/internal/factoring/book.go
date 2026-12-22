// Package factoring owns facilities, frozen invoice terms and their collections.
package factoring

type Book struct {
	Today      int64
	Facilities map[string]*Facility
	Caps       map[string]*Sublimit
	Loans      map[string]*Loan
	Recoveries map[string]Recovery
}

func New() *Book {
	return &Book{Today: 1, Facilities: map[string]*Facility{}, Caps: map[string]*Sublimit{}, Loans: map[string]*Loan{}, Recoveries: map[string]Recovery{}}
}

type Terms struct{ Limit, Margin, Fee int64 }

type Facility struct {
	Unit, Company, Underwriter, Status string
	Terms
}

type Sublimit struct {
	Facility, Buyer string
	Cap             int64
}

type Loan struct {
	Sublimit, Invoice, Requester                  string
	Base, InitialPaid, Due, Margin, Rate, Maximum int64
	Status                                        string
	Principal                                     int64 // Original signed amount, including after repayment.
	Wire                                          string
	Start                                         int64
	// Running balances as of ChargedTo (exclusive).
	PrincipalDue, UnpaidFee, ObservedPaid, ChargedTo, Surplus, WrittenOff int64
}

type Recovery struct {
	Loan, Wire                         string
	Day, Cash, Fee, Principal, Surplus int64
}

// Each outbound port returns an empty failure code on success.
type Directory interface {
	Unit(id string) (company string, active bool, failure string)
}
type Invoice struct {
	Buyer           string
	Base, Paid, Due int64
	Open            bool
}
type Receivables interface {
	Invoice(id string) (Invoice, string)
}
type Authority interface {
	Release(id, actor, mandate, unit string, principal int64) string
}
type Settlement interface {
	Transfer(id string) (principal int64, final bool, failure string)
}

func (b *Book) Advance(day int64) string {
	if day <= b.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	b.Today = day
	return ""
}

func positive(n int64) bool { return n >= 1 && n <= 1000000 }

func (t Terms) valid() bool {
	return positive(t.Limit) && t.Margin >= 1 && t.Margin <= 9000 && t.Fee >= 0 && t.Fee <= 100
}

func (b *Book) Line(id, unit, underwriter string, t Terms, directory Directory) string {
	if b.Facilities[id] != nil {
		return "duplicate"
	}
	if !t.valid() {
		return "invalid"
	}
	company, active, err := directory.Unit(unit)
	if err != "" {
		return err
	}
	if !active {
		return "conflict"
	}
	b.Facilities[id] = &Facility{Unit: unit, Company: company, Underwriter: underwriter, Terms: t, Status: "available"}
	return ""
}

func (f *Facility) require(status string) string {
	if f == nil {
		return "missing"
	}
	if f.Status != status {
		return "conflict"
	}
	return ""
}

func (f *Facility) Freeze() string {
	if err := f.require("available"); err != "" {
		return err
	}
	f.Status = "frozen"
	return ""
}

func (f *Facility) Thaw() string {
	if err := f.require("frozen"); err != "" {
		return err
	}
	f.Status = "available"
	return ""
}

// Derive commitments from loans so every decision uses the same outstanding
// principal, without synchronizing separate totals on both levels.
func (b *Book) Committed(facility, sublimit string) int64 {
	var total int64
	for _, l := range b.Loans {
		if b.Caps[l.Sublimit].Facility != facility || (sublimit != "" && l.Sublimit != sublimit) {
			continue
		}
		if l.Status == "approved" {
			total += l.Principal
		} else {
			total += l.PrincipalDue
		}
	}
	return total
}

func (b *Book) Revise(id string, t Terms) string {
	f := b.Facilities[id]
	if err := f.require("available"); err != "" {
		return err
	}
	if !t.valid() {
		return "invalid"
	}
	if t.Limit < b.Committed(id, "") {
		return "limit"
	}
	f.Terms = t
	return ""
}

func (b *Book) Cap(id, facility, buyer string, amount int64) string {
	if b.Caps[id] != nil {
		return "duplicate"
	}
	if err := b.Facilities[facility].require("available"); err != "" {
		return err
	}
	for _, s := range b.Caps {
		if s.Facility == facility && s.Buyer == buyer {
			return "duplicate"
		}
	}
	if !positive(amount) {
		return "invalid"
	}
	b.Caps[id] = &Sublimit{Facility: facility, Buyer: buyer, Cap: amount}
	return ""
}

func (b *Book) Adjust(id string, amount int64) string {
	s := b.Caps[id]
	if s == nil {
		return "missing"
	}
	if !positive(amount) {
		return "invalid"
	}
	if amount < b.Committed(s.Facility, id) {
		return "exposure"
	}
	s.Cap = amount
	return ""
}
