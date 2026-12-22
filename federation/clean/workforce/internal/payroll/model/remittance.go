package model

type Run struct {
	Company, Preparer, Status string
	Week                      int
	Slips                     map[string]*Slip
}

type Totals struct{ Gross, Withheld, Paid int64 }

func (r Run) Totals() Totals {
	var t Totals
	for _, s := range r.Slips {
		t.Gross += s.Gross
		t.Withheld += s.Withheld
		t.Paid += s.Paid
	}
	return t
}
func (t Totals) Outstanding() int64 { return t.Gross - t.Withheld - t.Paid }

type Payment struct {
	Run, Identity, Status, Wire string
	Amount                      int64
}

type Payments map[string]*Payment

func (p Payments) Reserved(run, identity string) int64 {
	var amount int64
	for _, x := range p {
		if x.Run == run && x.Status == "pending" && (identity == "" || x.Identity == identity) {
			amount += x.Amount
		}
	}
	return amount
}

func (p Payments) Used(wire string) bool {
	for _, x := range p {
		if x.Wire == wire {
			return true
		}
	}
	return false
}
