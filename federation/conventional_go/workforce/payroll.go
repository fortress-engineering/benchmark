package workforce

import "network/wire"

type profile struct {
	Worker, Status  string
	Rate, Allowance int64
}

type run struct {
	Company, Preparer, Status string
	Week                      int
	Slips                     map[string]*slip
}

type payroll struct {
	Profiles      map[string]*profile
	Runs          map[string]*run
	Contributions map[string]*contribution
	Remittances   map[string]*remittance
}

// Payroll collects approved attendance, calculates weekly slips and tracks
// separate remittances against each slip.
func Payroll(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	p := payroll{
		Profiles: map[string]*profile{}, Runs: map[string]*run{},
		Contributions: map[string]*contribution{}, Remittances: map[string]*remittance{},
	}
	restore(previous, "payroll/1", &p)
	return finish(previous, "payroll/1", &p, p.execute(c, call))
}

func (p *payroll) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "enroll", "change", "block", "unblock", "profile":
		return p.election(c, call)
	case "run":
		if p.Runs[c.ID] != nil {
			return result("duplicate")
		}
		if c.Day < 1 || c.Day > 5953 {
			return result("invalid")
		}
		for _, r := range p.Runs {
			if r.Company == c.Ref && r.Week == c.Day && r.Status != "void" {
				return result("duplicate")
			}
		}
		p.Runs[c.ID] = &run{Company: c.Ref, Week: c.Day, Preparer: c.Actor, Status: "collecting"}
		return result("ok")
	case "import":
		return p.collect(c, call)
	case "drop", "source":
		item := p.Contributions[c.ID]
		if item == nil {
			return result("missing")
		}
		if c.Op == "source" {
			return row(c.ID, "%s:%s:%s:%d:%d:%d:%d:%s:%s", item.Run, item.Shift, item.Identity, item.Start, item.End, item.Wage, item.Hours, item.Flags, item.Status)
		}
		if item.Status != "included" || p.Runs[item.Run].Status != "collecting" {
			return result("conflict")
		}
		item.Status = "removed"
		return result("ok")
	case "verify", "calculate", "reopen", "void", "slip", "submit", "authorize", "close", "summary":
		r := p.Runs[c.ID]
		if r == nil {
			return result("missing")
		}
		return p.runCommand(c, r, call)
	case "release":
		return p.reserve(c)
	case "cancel", "confirm", "payment":
		return p.remit(c, call)
	case "liability":
		return p.liability(c.ID)
	default:
		return result("unknown")
	}
}

func (p *payroll) election(c wire.Command, call wire.Call) wire.Result {
	prof := p.Profiles[c.ID]
	if c.Op == "enroll" {
		if prof != nil {
			return result("duplicate")
		}
		reply := contact(call, "roster", wire.Command{Op: "worker", ID: c.Ref})
		if reply.Code != "ok" {
			return reply
		}
		if fields(reply, c.Ref, 5)[1] != c.ID {
			return result("mismatch")
		}
		prof = &profile{Worker: c.Ref, Status: "active"}
	}
	if prof == nil {
		return result("missing")
	}
	switch c.Op {
	case "profile":
		return row(c.ID, "%s:%d:%d:%s", prof.Worker, prof.Rate, prof.Allowance, prof.Status)
	case "unblock":
		if prof.Status != "blocked" {
			return result("conflict")
		}
		prof.Status = "active"
	case "block":
		if prof.Status != "active" {
			return result("conflict")
		}
		prof.Status = "blocked"
	case "enroll", "change":
		if prof.Status != "active" {
			return result("conflict")
		}
		if c.Tax < 0 || c.Tax > 10000 || c.Amount < 0 || c.Amount > 1000000 {
			return result("invalid")
		}
		prof.Rate, prof.Allowance = int64(c.Tax), int64(c.Amount)
		p.Profiles[c.ID] = prof
	}
	return result("ok")
}

func (p *payroll) runCommand(c wire.Command, r *run, call wire.Call) wire.Result {
	switch c.Op {
	case "verify":
		if r.Status != "collecting" {
			return result("conflict")
		}
		return p.verify(c, r, call)
	case "calculate":
		if r.Status != "collecting" {
			return result("conflict")
		}
		return p.calculate(c.ID, r)
	case "reopen":
		if r.Status != "calculated" {
			return result("conflict")
		}
		r.Status, r.Slips = "collecting", nil
	case "void":
		if r.Status != "collecting" && r.Status != "calculated" {
			return result("conflict")
		}
		r.Status = "void"
	case "slip":
		s := r.Slips[c.Ref]
		if s == nil {
			return result("missing")
		}
		return s.projection(c.Ref, c.Version)
	case "submit":
		if r.Status != "calculated" {
			return result("conflict")
		}
		r.Status = "submitted"
	case "authorize":
		if r.Status != "submitted" {
			return result("conflict")
		}
		if c.Actor == r.Preparer {
			return result("separation")
		}
		sign := wire.Command{Op: "sign", ID: c.ID, Ref: c.Ref, Site: c.Site, Actor: c.Actor, Key: "payroll", Kind: "release", Amount: len(r.Slips)}
		reply := contact(call, "charter", sign)
		if reply.Code != "ok" {
			return reply
		}
		r.Status = "authorized"
	case "close":
		if r.Status != "authorized" {
			return result("conflict")
		}
		for _, s := range r.Slips {
			if s.outstanding() != 0 {
				return result("balance")
			}
		}
		r.Status = "closed"
	case "summary":
		sums := r.totals()
		return row(c.ID, "%s:%d:%s:%s:%d:%d:%d:%d", r.Company, r.Week, r.Preparer, r.Status, len(r.Slips), sums.Gross, sums.Withheld, sums.Paid)
	}
	return result("ok")
}
