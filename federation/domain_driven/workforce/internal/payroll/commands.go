package payroll

import (
	"network/group/workforce/internal/exchange"
	"network/wire"
)

func (b *register) Execute(c wire.Command, call wire.Call) (exchange.Rows, string) {
	id := c.ID
	p := peers{call}
	switch c.Op {
	case "enroll":
		return nil, b.enroll(id, c.Ref, election{int64(c.Tax), int64(c.Amount)}, p.identity)
	case "change":
		return nil, b.Profiles[id].change(election{int64(c.Tax), int64(c.Amount)})
	case "block":
		return nil, b.Profiles[id].setStatus("active", "blocked")
	case "unblock":
		return nil, b.Profiles[id].setStatus("blocked", "active")
	case "run":
		return nil, b.start(id, c.Ref, c.Day, c.Actor)
	case "import":
		return nil, b.importShift(id, c.Ref, c.Key, p.approved)
	case "drop":
		return nil, b.drop(id)
	case "calculate":
		return nil, b.Runs[id].calculate(b.Profiles)
	case "reopen":
		return nil, b.Runs[id].reopen()
	case "void":
		return nil, b.Runs[id].void()
	case "submit":
		return nil, b.Runs[id].submit()
	case "authorize":
		return nil, b.Runs[id].authorize(id, c.Site, c.Ref, c.Actor, p.sign)
	case "release":
		return nil, b.release(id, c.Ref, c.Key, int64(c.Amount))
	case "cancel":
		return nil, b.cancel(id)
	case "confirm":
		return nil, b.confirm(id, c.Ref, p.settlement)
	case "close":
		return nil, b.Runs[id].close()
	case "verify":
		r := b.Runs[id]
		if r == nil {
			return nil, "missing"
		}
		if r.Status != "collecting" {
			return nil, "conflict"
		}
		profile := b.Profiles[c.Ref]
		if profile == nil {
			return nil, "missing"
		}
		expected, code := p.week(profile.Worker, r.Week)
		if code != "" {
			return nil, code
		}
		v := r.verify(c.Ref, expected)
		return exchange.One(id, v.Match, v.Absent, v.Unexpected, v.Different)
	default:
		return b.project(c)
	}
}

func (b *register) project(c wire.Command) (exchange.Rows, string) {
	id := c.ID
	switch c.Op {
	case "profile":
		p := b.Profiles[id]
		if p == nil {
			return nil, "missing"
		}
		return exchange.One(id, p.Worker, p.Election.Rate, p.Election.Allowance, p.Status)
	case "source":
		key, source := b.source(id)
		if source == nil {
			return nil, "missing"
		}
		w := source.Work
		return exchange.One(id, key, source.Shift, w.Identity, w.Start, w.End, w.Wage, w.Contracted, w.Flags, source.Status)
	case "slip":
		r := b.Runs[id]
		if r == nil || r.Slips[c.Ref] == nil {
			return nil, "missing"
		}
		s := r.Slips[c.Ref]
		fields := []any{s.Hours, s.Overtime, s.Holidays, s.Gross, s.Withheld, s.Net}
		if c.Version != 1 {
			fields = append(fields, s.Paid, s.outstanding())
		}
		return exchange.One(c.Ref, fields...)
	case "payment":
		key, m := b.payment(id)
		if m == nil {
			return nil, "missing"
		}
		return exchange.One(id, key, m.Identity, m.Amount, m.Status, m.Wire)
	case "summary":
		r := b.Runs[id]
		if r == nil {
			return nil, "missing"
		}
		t := r.totals()
		return exchange.One(id, r.Company, r.Week, r.Preparer, r.Status, len(r.Slips), t.Gross, t.Withheld, t.Paid)
	case "liability":
		rows := exchange.Rows{}
		for key, r := range b.Runs {
			if r.Company == id && (r.Status == "authorized" || r.Status == "closed") {
				t := r.totals()
				rows[key] = exchange.FieldList(r.Week, t.Outstanding, t.Reserved, t.Withheld)
			}
		}
		return rows, ""
	}
	return nil, "unknown"
}
