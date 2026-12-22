package capital

import (
	"encoding/json"
	"fmt"

	"network/wire"
)

type creditBook struct {
	Today      int
	Facilities map[string]*facility
	Sublimits  map[string]*sublimit
	Loans      map[string]*loan
	Recoveries map[string]*recovery
}

type facility struct {
	Unit, Company, Underwriter, Status string
	Limit, Margin, Fee                 int64
}

type sublimit struct {
	Facility, Buyer string
	Cap             int64
}

type loan struct {
	Sublimit, Invoice, Requester, Status          string
	Base, InitialPaid, Due, Margin, Rate, Maximum int64

	// Original advance and proof stay visible after settlement.
	Principal int64
	Wire      string
	Start     int

	PrincipalDue, UnpaidFee, ObservedPaid, Surplus, WrittenOff int64
	LastApplied                                                int
}

// Factor handles one financing command against a private snapshot.
func Factor(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var b creditBook
	if previous == nil {
		b = creditBook{
			Today: 1, Facilities: make(map[string]*facility), Sublimits: make(map[string]*sublimit),
			Loans: make(map[string]*loan), Recoveries: make(map[string]*recovery),
		}
	} else {
		if err := json.Unmarshal(previous, &b); err != nil {
			panic(err)
		}
		if b.Today < 1 || b.Today > 365000 || b.Facilities == nil || b.Sublimits == nil || b.Loans == nil || b.Recoveries == nil {
			panic("invalid factor snapshot")
		}
	}
	return finish(previous, &b, b.execute(c, call))
}

func (b *creditBook) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= b.Today {
			return code("stale")
		}
		if c.Day > 365000 {
			return code("invalid")
		}
		b.Today = c.Day
	case "line":
		if b.Facilities[c.ID] != nil {
			return code("duplicate")
		}
		if !validTerms(c) {
			return code("invalid")
		}
		unit, r := lookup(call, "charter", "unit", c.Site, 4)
		if r.Code != "ok" {
			return r
		}
		if unit[3] != "active" {
			return code("conflict")
		}
		b.Facilities[c.ID] = &facility{
			Unit: c.Site, Company: unit[0], Underwriter: c.Actor, Status: "available",
			Limit: int64(c.Amount), Margin: int64(c.Units), Fee: int64(c.Tax),
		}
	case "freeze", "thaw", "revise", "facility", "portfolio":
		return b.manageFacility(c)
	case "cap":
		if b.Sublimits[c.ID] != nil {
			return code("duplicate")
		}
		f := b.Facilities[c.Ref]
		if f == nil {
			return code("missing")
		}
		if f.Status != "available" {
			return code("conflict")
		}
		for _, s := range b.Sublimits {
			if s.Facility == c.Ref && s.Buyer == c.Key {
				return code("duplicate")
			}
		}
		if !validCredit(c.Amount) {
			return code("invalid")
		}
		b.Sublimits[c.ID] = &sublimit{Facility: c.Ref, Buyer: c.Key, Cap: int64(c.Amount)}
	case "adjust", "debtor":
		s := b.Sublimits[c.ID]
		if s == nil {
			return code("missing")
		}
		_, used := b.committed(s.Facility, c.ID)
		if c.Op == "debtor" {
			return row(c.ID, "%s:%s:%d:%d", s.Facility, s.Buyer, s.Cap, used)
		}
		if !validCredit(c.Amount) {
			return code("invalid")
		}
		if int64(c.Amount) < used {
			return code("exposure")
		}
		s.Cap = int64(c.Amount)
	case "application":
		return b.apply(c, call)
	case "decline", "withdraw", "approve", "fund", "loan", "exposure", "age", "contest", "uphold", "writeoff", "release":
		l := b.Loans[c.ID]
		if l == nil {
			return code("missing")
		}
		return b.manageLoan(c, call, l)
	case "collect", "recourse":
		return b.recover(c, call)
	case "recovery":
		p := b.Recoveries[c.ID]
		if p == nil {
			return code("missing")
		}
		return row(c.ID, "%s:%d:%s:%d:%d:%d:%d", p.Loan, p.Day, identifier(p.Wire), p.Cash, p.Fee, p.Principal, p.Surplus)
	default:
		return code("unknown")
	}
	return code("ok")
}

func validCredit(n int) bool { return n >= 1 && n <= 1_000_000 }

func validTerms(c wire.Command) bool {
	return validCredit(c.Amount) && c.Units >= 1 && c.Units <= 9000 && c.Tax >= 0 && c.Tax <= 100
}

// Derive both limits from the same set of obligations. Unfunded approvals
// reserve their face amount. Funding replaces that reserve with principal due.
func (b *creditBook) committed(facilityID, sublimitID string) (total, debtor int64) {
	for _, l := range b.Loans {
		if b.Sublimits[l.Sublimit].Facility != facilityID {
			continue
		}
		amount := l.PrincipalDue
		if l.Status == "approved" {
			amount = l.Principal
		}
		total += amount
		if l.Sublimit == sublimitID {
			debtor += amount
		}
	}
	return total, debtor
}

func (b *creditBook) manageFacility(c wire.Command) wire.Result {
	f := b.Facilities[c.ID]
	if f == nil {
		return code("missing")
	}
	switch c.Op {
	case "facility":
		used, _ := b.committed(c.ID, "")
		return row(c.ID, "%s:%s:%s:%d:%d:%d:%s:%d", f.Unit, f.Company, f.Underwriter, f.Limit, f.Margin, f.Fee, f.Status, used)
	case "portfolio":
		rows := make(map[string]string)
		for id, l := range b.Loans {
			s := b.Sublimits[l.Sublimit]
			if s.Facility == c.ID && l.Wire != "" {
				rows[id] = fmt.Sprintf("%s:%s:%d:%d:%d", s.Buyer, l.Status, l.PrincipalDue, l.feeDue(b.Today), l.WrittenOff)
			}
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "freeze":
		if f.Status != "available" {
			return code("conflict")
		}
		f.Status = "frozen"
	case "thaw":
		if f.Status != "frozen" {
			return code("conflict")
		}
		f.Status = "available"
	case "revise":
		if f.Status != "available" {
			return code("conflict")
		}
		if !validTerms(c) {
			return code("invalid")
		}
		used, _ := b.committed(c.ID, "")
		if int64(c.Amount) < used {
			return code("limit")
		}
		f.Limit, f.Margin, f.Fee = int64(c.Amount), int64(c.Units), int64(c.Tax)
	}
	return code("ok")
}

func (b *creditBook) apply(c wire.Command, call wire.Call) wire.Result {
	if b.Loans[c.ID] != nil {
		return code("duplicate")
	}
	s := b.Sublimits[c.Ref]
	if s == nil {
		return code("missing")
	}
	f := b.Facilities[s.Facility]
	if f.Status != "available" {
		return code("conflict")
	}
	for _, l := range b.Loans {
		if l.Invoice == c.Key && l.Status != "withdrawn" && l.Status != "declined" {
			return code("duplicate")
		}
	}
	if c.Actor == f.Underwriter {
		return code("separation")
	}
	invoice, r := lookup(call, "sales", "receivable", c.Key, 9)
	if r.Code != "ok" {
		return r
	}
	if invoice[1] != s.Buyer {
		return code("mismatch")
	}
	base, due, paid := number(invoice[3]), number(invoice[4]), number(invoice[6])
	outstanding := base - paid
	if invoice[8] != "open" || outstanding <= 0 {
		return code("settled")
	}
	if due <= int64(b.Today) {
		return code("late")
	}
	if outstanding > 1_000_000 {
		return code("invalid")
	}
	maximum := outstanding * f.Margin / 10_000
	if maximum == 0 {
		return code("small")
	}
	b.Loans[c.ID] = &loan{
		Sublimit: c.Ref, Invoice: c.Key, Requester: c.Actor, Status: "proposed",
		Base: base, InitialPaid: paid, Due: due, Margin: f.Margin, Rate: f.Fee, Maximum: maximum,
		ObservedPaid: paid,
	}
	return code("ok")
}

func (b *creditBook) manageLoan(c wire.Command, call wire.Call, l *loan) wire.Result {
	s := b.Sublimits[l.Sublimit]
	f := b.Facilities[s.Facility]
	switch c.Op {
	case "loan":
		value := fmt.Sprintf("%s:%s:%s:%d:%d:%d:%d:%d:%d:%s",
			l.Sublimit, l.Invoice, l.Requester, l.Base, l.InitialPaid, l.Due, l.Margin, l.Rate, l.Maximum, l.Status)
		if c.Version != 1 {
			value += fmt.Sprintf(":%d:%s:%d", l.Principal, identifier(l.Wire), l.Start)
		}
		return row(c.ID, "%s", value)
	case "decline":
		if l.Status != "proposed" {
			return code("conflict")
		}
		if c.Actor != f.Underwriter {
			return code("denied")
		}
		l.Status = "declined"
	case "withdraw":
		if l.Status != "proposed" && l.Status != "approved" {
			return code("conflict")
		}
		if c.Actor != l.Requester {
			return code("denied")
		}
		l.Status = "withdrawn"
	case "approve":
		if l.Status != "proposed" {
			return code("conflict")
		}
		if c.Actor != f.Underwriter {
			return code("denied")
		}
		if f.Status != "available" {
			return code("conflict")
		}
		if int64(b.Today) >= l.Due {
			return code("late")
		}
		amount := int64(c.Amount)
		if amount <= 0 || amount > l.Maximum {
			return code("invalid")
		}
		total, debtor := b.committed(s.Facility, l.Sublimit)
		if total+amount > f.Limit {
			return code("limit")
		}
		if debtor+amount > s.Cap {
			return code("exposure")
		}
		r := contact(call, "charter", wire.Command{
			Op: "sign", ID: c.ID, Actor: c.Actor, Ref: c.Ref, Site: f.Unit,
			Key: "factor", Kind: "release", Amount: c.Amount,
		})
		if r.Code != "ok" {
			return r
		}
		l.Status, l.Principal = "approved", amount
	case "fund":
		if l.Status != "approved" {
			return code("conflict")
		}
		if b.usedWire(c.Ref) {
			return code("duplicate")
		}
		transfer, r := lookup(call, "treasury", "wire", c.Ref, 8)
		if r.Code != "ok" {
			return r
		}
		if transfer[7] != "final" {
			return code("waiting")
		}
		if number(transfer[1]) != l.Principal {
			return code("mismatch")
		}
		l.Status, l.Wire, l.Start = "live", c.Ref, b.Today
		l.PrincipalDue, l.LastApplied = l.Principal, b.Today
	default:
		return l.service(c, b.Today, f.Underwriter)
	}
	return code("ok")
}
