package workforce

import (
	"network/group/workforce/internal/payroll"
	"network/group/workforce/internal/payroll/model"
	"network/wire"
)

// Payroll handles one independently committed weekly settlement request.
func Payroll(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	l := restore("payroll", previous, payroll.New)
	output, err := settle(l, c, peers{call})
	return finish("payroll", previous, l, output, err)
}

func settle(l *payroll.Ledger, c wire.Command, p peers) (rows, string) {
	id := c.ID
	election := model.Election{Rate: int64(c.Tax), Allowance: int64(c.Amount)}
	switch c.Op {
	case "enroll":
		return nil, l.Enroll(id, c.Ref, election, p)
	case "change":
		return nil, l.Change(id, election)
	case "block", "unblock":
		return nil, l.Block(id, c.Op == "block")
	case "run":
		return nil, l.Run(id, c.Ref, c.Day, c.Actor)
	case "import":
		return nil, l.Import(id, c.Ref, c.Key, p)
	case "drop":
		return nil, l.Drop(id)
	case "verify":
		counts, err := l.Verify(id, c.Ref, p)
		return one(id, counts.Match, counts.Absent, counts.Unexpected, counts.Different), err
	case "calculate":
		return nil, l.Calculate(id)
	case "reopen":
		return nil, l.Reopen(id)
	case "void":
		return nil, l.Void(id)
	case "submit":
		return nil, l.Submit(id)
	case "authorize":
		return nil, l.Authorize(id, c.Ref, c.Site, c.Actor, p)
	case "release":
		return nil, l.Release(id, c.Ref, c.Key, int64(c.Amount))
	case "cancel":
		return nil, l.Cancel(id)
	case "confirm":
		return nil, l.Confirm(id, c.Ref, p)
	case "close":
		return nil, l.Close(id)
	default:
		return payrollView(l, c)
	}
}

func payrollView(l *payroll.Ledger, c wire.Command) (rows, string) {
	id := c.ID
	switch c.Op {
	case "profile":
		p := l.Profiles[id]
		if p == nil {
			return nil, "missing"
		}
		return one(id, p.Worker, p.Rate, p.Allowance, p.Status), ""
	case "source":
		s := l.Sources[id]
		if s == nil {
			return nil, "missing"
		}
		return one(id, s.Run, s.Shift, s.Identity, s.Start, s.End, s.Wage, s.Hours, s.Flags, s.Status), ""
	case "slip":
		r := l.Runs[id]
		if r == nil || r.Slips[c.Ref] == nil {
			return nil, "missing"
		}
		s := r.Slips[c.Ref]
		fields := []any{s.Hours, s.Overtime, s.Holidays, s.Gross, s.Withheld, s.Net()}
		if c.Version != 1 {
			fields = append(fields, s.Paid, s.Outstanding())
		}
		return one(c.Ref, fields...), ""
	case "payment":
		p := l.Payments[id]
		if p == nil {
			return nil, "missing"
		}
		return one(id, p.Run, p.Identity, p.Amount, p.Status, p.Wire), ""
	case "summary":
		r := l.Runs[id]
		if r == nil {
			return nil, "missing"
		}
		t := r.Totals()
		return one(id, r.Company, r.Week, r.Preparer, r.Status, len(r.Slips), t.Gross, t.Withheld, t.Paid), ""
	case "liability":
		out := rows{}
		for run, due := range l.Liabilities(id) {
			out[run] = row(due.Week, due.Outstanding, due.Reserved, due.Withheld)
		}
		return out, ""
	default:
		return nil, "unknown"
	}
}
