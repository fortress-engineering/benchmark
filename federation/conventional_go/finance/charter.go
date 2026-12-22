package finance

import (
	"encoding/json"

	"network/wire"
)

type company struct {
	Owner, Currency, Status string
}

type unit struct {
	Company, Supervisor string
	Ceiling             int
	Status              string
}

type registry struct {
	Generation, Today int
	Companies         map[string]*company
	Units             map[string]*unit
	Mandates          map[string]*mandate
	Signatures        map[string]signature
}

// Charter supplies the directory and records signatures without calling peers.
func Charter(previous []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
	var r registry
	if previous == nil {
		r.Generation, r.Today = 1, 1
		r.Companies = make(map[string]*company)
		r.Units = make(map[string]*unit)
		r.Mandates = make(map[string]*mandate)
		r.Signatures = make(map[string]signature)
	} else {
		if err := json.Unmarshal(previous, &r); err != nil {
			panic(err)
		}
		if !date(r.Today) || (r.Generation != 1 && r.Generation != 2) ||
			r.Companies == nil || r.Units == nil || r.Mandates == nil || r.Signatures == nil {
			panic("invalid charter snapshot")
		}
		for _, m := range r.Mandates {
			if m == nil || (m.Terms != nil) != (r.Generation == 2) {
				panic("inconsistent mandate generation")
			}
		}
	}
	return finish(previous, &r, r.execute(c))
}

func (r *registry) execute(c wire.Command) wire.Result {
	switch c.Op {
	case "generation":
		return row("schema", r.Generation, r.Today)
	case "advance":
		return advance(&r.Today, c.Day)
	case "upgrade":
		return r.upgrade()
	case "grant":
		return r.grant(c)
	case "sponsor":
		return r.sponsor(c)
	case "revoke":
		return r.revoke(c)
	case "permit", "terms":
		return r.describe(c)
	case "sign":
		return r.sign(c)
	case "receipt", "audit", "usage":
		return r.history(c)
	case "company":
		if r.Companies[c.ID] != nil {
			return status("duplicate")
		}
		r.Companies[c.ID] = &company{Owner: c.Actor, Currency: c.Kind, Status: "active"}
	case "branch":
		if r.Units[c.ID] != nil {
			return status("duplicate")
		}
		parent := r.Companies[c.Ref]
		if parent == nil {
			return status("missing")
		}
		if parent.Status != "active" {
			return status("conflict")
		}
		if parent.Owner == c.Actor {
			return status("separation")
		}
		if !positive(c.Amount) {
			return status("invalid")
		}
		r.Units[c.ID] = &unit{Company: c.Ref, Supervisor: c.Actor, Ceiling: c.Amount, Status: "active"}
	case "freeze", "thaw", "firm":
		f := r.Companies[c.ID]
		if f == nil {
			return status("missing")
		}
		if c.Op == "firm" {
			return row(c.ID, f.Owner, f.Currency, f.Status)
		}
		if c.Op == "freeze" {
			if f.Status != "active" {
				return status("conflict")
			}
			f.Status = "frozen"
		} else {
			if f.Status != "frozen" {
				return status("conflict")
			}
			f.Status = "active"
		}
	case "unit", "halt", "resume", "appoint", "cap":
		return r.manageUnit(c)
	default:
		return status("unknown")
	}
	return status("ok")
}

func (r *registry) manageUnit(c wire.Command) wire.Result {
	u := r.Units[c.ID]
	if u == nil {
		return status("missing")
	}
	if c.Op == "unit" {
		return row(c.ID, u.Company, u.Supervisor, u.Ceiling, u.Status)
	}
	if c.Op == "resume" {
		if u.Status != "halted" {
			return status("conflict")
		}
		u.Status = "active"
		return status("ok")
	}
	if u.Status != "active" {
		return status("conflict")
	}
	switch c.Op {
	case "halt":
		u.Status = "halted"
	case "cap":
		if !positive(c.Amount) {
			return status("invalid")
		}
		u.Ceiling = c.Amount
	case "appoint":
		f := r.Companies[u.Company]
		if f.Status != "active" {
			return status("conflict")
		}
		if c.Actor == f.Owner || c.Actor == u.Supervisor {
			return status("separation")
		}
		u.Supervisor = c.Actor
	}
	return status("ok")
}
