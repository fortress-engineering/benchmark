package workforce

import (
	"fmt"

	"network/group/workforce/internal/payroll"
	"network/wire"
)

func settle(l *payroll.Ledger, c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "enroll":
		return status(l.Enroll(c.ID, c.Ref, payroll.Election{Rate: c.Tax, Allowance: c.Amount}, attendance{call}))
	case "change":
		return status(l.Change(c.ID, payroll.Election{Rate: c.Tax, Allowance: c.Amount}))
	case "block", "unblock":
		return status(l.Block(c.ID, c.Op == "block"))
	case "run":
		return status(l.Start(c.ID, c.Ref, c.Actor, c.Day))
	case "import":
		return status(l.Import(c.ID, c.Ref, c.Key, attendance{call}))
	case "drop":
		return status(l.Drop(c.ID))
	case "verify":
		comparison, code := l.Verify(c.ID, c.Ref, attendance{call})
		if code != "ok" {
			return status(code)
		}
		return one(c.ID, "%d:%d:%d:%d", comparison.Match, comparison.Absent, comparison.Unexpected, comparison.Different)
	case "calculate":
		return status(l.Calculate(c.ID))
	case "reopen":
		return status(l.Reopen(c.ID))
	case "void":
		return status(l.Void(c.ID))
	case "submit":
		return status(l.Submit(c.ID))
	case "authorize":
		return status(l.Authorize(c.ID, c.Ref, c.Site, c.Actor, charter{call}))
	case "release":
		return status(l.Release(c.ID, c.Ref, c.Key, int64(c.Amount)))
	case "cancel":
		return status(l.Cancel(c.ID))
	case "confirm":
		return status(l.Confirm(c.ID, c.Ref, treasury{call}))
	case "close":
		return status(l.Close(c.ID))
	default:
		return payrollRead(l, c)
	}
}

func payrollRead(l *payroll.Ledger, c wire.Command) wire.Result {
	switch c.Op {
	case "profile":
		p := l.Profiles[c.ID]
		if p == nil {
			return status("missing")
		}
		return one(c.ID, "%s:%d:%d:%s", p.Worker, p.Election.Rate, p.Election.Allowance, p.Status)
	case "source":
		v := l.Sources[c.ID]
		if v == nil {
			return status("missing")
		}
		return one(c.ID, "%s:%s:%s:%d:%d:%d:%d:%s:%s", v.Run, v.Shift, v.Identity, v.Start, v.End, v.Wage, v.Contract, v.Flags, v.Status)
	case "slip":
		s := l.Slip(c.ID, c.Ref)
		if s == nil {
			return status("missing")
		}
		line := fmt.Sprintf("%d:%d:%d:%d:%d:%d", s.Worked, s.Overtime, s.Holiday, s.Gross, s.Withheld, s.Net())
		if c.Version != 1 {
			line += fmt.Sprintf(":%d:%d", s.Paid, s.Outstanding())
		}
		return one(c.Ref, "%s", line)
	case "payment":
		p := l.Payments[c.ID]
		if p == nil {
			return status("missing")
		}
		return one(c.ID, "%s:%s:%d:%s:%s", p.Run, p.Identity, p.Amount, p.Status, identifier(p.Wire))
	case "summary":
		r := l.Runs[c.ID]
		if r == nil {
			return status("missing")
		}
		t := r.Totals()
		return one(c.ID, "%s:%d:%s:%s:%d:%d:%d:%d", r.Company, r.Week, r.Preparer, r.Status, len(r.Slips), t.Gross, t.Withheld, t.Paid)
	case "liability":
		values := map[string]string{}
		for id, v := range l.Liability(c.ID) {
			values[id] = fmt.Sprintf("%d:%d:%d:%d", v.Week, v.Totals.Outstanding(), v.Totals.Reserved, v.Totals.Withheld)
		}
		return rows(values)
	default:
		return status("unknown")
	}
}
