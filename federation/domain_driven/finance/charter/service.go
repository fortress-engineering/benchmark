package charter

import (
	"encoding/json"
	"network/wire"
)

func restore(previous []byte) *register {
	if previous == nil {
		return &register{
			directory:  directory{Companies: map[string]*company{}, Units: map[string]*unit{}},
			Generation: 1, Today: 1, Mandates: map[string]*mandate{},
			Receipts: map[string]map[string]receipt{},
		}
	}
	var r register
	if err := json.Unmarshal(previous, &r); err != nil {
		panic(err)
	}
	if r.Generation != 1 && r.Generation != 2 || r.Today < 1 || r.Today > 365000 ||
		r.Companies == nil || r.Units == nil || r.Mandates == nil || r.Receipts == nil {
		panic("invalid charter register")
	}
	for _, m := range r.Mandates {
		if (m.Terms != nil) != (r.Generation == 2) {
			panic("incomplete mandate migration")
		}
	}
	return &r
}

func Handle(previous []byte, c wire.Command) ([]byte, wire.Result) {
	r := restore(previous)
	switch c.Op {
	case "firm", "unit", "permit", "terms", "generation", "receipt", "usage", "audit":
		return previous, r.lookup(c)
	}
	result := wire.Result{Code: r.execute(c)}
	if result.Code != "ok" {
		return previous, result
	}
	next, err := json.Marshal(r)
	if err != nil {
		panic(err)
	}
	return next, result
}

func (r *register) execute(c wire.Command) string {
	switch c.Op {
	case "company":
		return r.incorporate(c.ID, c.Actor, c.Kind)
	case "branch":
		return r.branch(c.ID, c.Ref, c.Actor, c.Amount)
	case "freeze":
		return r.Companies[c.ID].transition("active", "frozen")
	case "thaw":
		return r.Companies[c.ID].transition("frozen", "active")
	case "halt":
		return r.Units[c.ID].transition("active", "halted")
	case "resume":
		return r.Units[c.ID].transition("halted", "active")
	case "appoint":
		return r.appoint(c.ID, c.Actor)
	case "cap":
		return r.Units[c.ID].cap(c.Amount)
	case "advance":
		return r.advance(c.Day)
	case "grant":
		return r.grant(c.ID, c.Ref, c.Actor, c.Key, c.Kind, c.Amount, c.Day)
	case "sponsor":
		return r.sponsor(c.ID, c.Ref, c.Actor, c.Key, c.Amount, c.Day, c.Units)
	case "revoke":
		return r.revoke(c.ID, c.Actor)
	case "upgrade":
		return r.upgrade()
	case "sign":
		return r.sign(c.Key, c.ID, signature{Mandate: c.Ref, Unit: c.Site, Holder: c.Actor, Role: c.Kind, Amount: c.Amount})
	}
	return "unknown"
}
