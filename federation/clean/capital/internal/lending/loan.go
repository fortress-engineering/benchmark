package lending

type Invoice struct {
	Buyer, Status string
	Base, Paid    int64
	Due           int
}

type Loan struct {
	Sublimit, Invoice, Requester string
	Base, InitialPaid            int64
	Due                          int
	Margin, Rate, Maximum        int64
	Status                       string
	Principal                    int64
	Wire                         string
	Start, AccruedThrough        int
	Balance                      Exposure
}

func Offer(sub, invoice, requester string, bill Invoice, terms Terms, today int) (*Loan, string) {
	outstanding := bill.Base - bill.Paid
	switch {
	case bill.Status != "open" || outstanding <= 0:
		return nil, "settled"
	case bill.Due <= today:
		return nil, "late"
	case !Positive(outstanding):
		return nil, "invalid"
	}
	limit := outstanding * terms.Margin / 10000
	if limit == 0 {
		return nil, "small"
	}
	return &Loan{
		Sublimit: sub, Invoice: invoice, Requester: requester, Base: bill.Base,
		InitialPaid: bill.Paid, Due: bill.Due, Margin: terms.Margin,
		Rate: terms.Fee, Maximum: limit, Status: "proposed",
	}, ""
}

func (l *Loan) Fund(day int, wire string) {
	l.Status, l.Start, l.Wire = "live", day, wire
	l.AccruedThrough = day - 1
	l.Balance = Exposure{Principal: l.Principal, ObservedPaid: l.InitialPaid}
}

type Exposure struct {
	Principal, Fee, ObservedPaid, Surplus, WrittenOff int64
}

// Principal can change only at a cash application. Between applications
// the rounded daily charge is constant, including while a dispute is open.
func (l Loan) Exposure(day int) Exposure {
	e := l.Balance
	daily := (e.Principal*l.Rate + 5000) / 10000
	e.Fee += daily * int64(day-1-l.AccruedThrough)
	return e
}

type Recovery struct {
	Loan                          string
	Day                           int
	Wire                          string
	Cash, Fee, Principal, Surplus int64
}

func (l *Loan) Apply(id string, day int, wire string, cash int64) *Recovery {
	e := l.Exposure(day)
	fee := min(e.Fee, cash)
	principal := min(e.Principal, cash-fee)
	surplus := cash - fee - principal
	e.Fee -= fee
	e.Principal -= principal
	e.Surplus += surplus
	if wire == "" {
		e.ObservedPaid += cash
	}
	if e.Fee == 0 && e.Principal == 0 {
		l.Status = "repaid"
	}
	l.Balance, l.AccruedThrough = e, day-1
	return &Recovery{Loan: id, Day: day, Wire: wire, Cash: cash, Fee: fee, Principal: principal, Surplus: surplus}
}

func (l *Loan) WriteOff(day int) {
	e := l.Exposure(day)
	e.WrittenOff, e.Fee, e.Principal = e.Principal+e.Fee, 0, 0
	l.Balance, l.AccruedThrough, l.Status = e, day-1, "writtenoff"
}
