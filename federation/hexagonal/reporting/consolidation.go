package reporting

import (
	"strconv"

	"network/group/reporting/internal/groups"
	"network/wire"
)

func Consolidation(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	register := loadRegister(previous)
	projection, failure := consolidate(register, c, peers{call})
	if failure != "" {
		return previous, wire.Result{Code: failure}
	}
	if projection == nil {
		return encode(register), wire.Result{Code: "ok"}
	}
	return previous, wire.Result{Code: "ok", Rows: projection}
}

func consolidate(r *groups.Register, c wire.Command, peer peers) (rows, string) {
	id := c.ID
	switch c.Op {
	case "group":
		return nil, r.Group(id, c.Actor, c.Kind)
	case "member":
		return nil, r.Member(id, c.Ref, c.Key, int64(c.Amount), peer)
	case "exclude", "reinstate":
		return nil, r.Exclude(id, c.Op == "exclude")
	case "stake":
		return nil, r.Stake(id, int64(c.Amount))
	case "open":
		return nil, r.Open(id, c.Ref, c.Key, c.Actor)
	case "rate":
		return nil, r.Rate(id, c.Ref, int64(c.Amount))
	case "gather":
		return nil, r.Gather(id, peer)
	case "classify":
		return nil, r.Classify(id, c.Ref, peer)
	case "match":
		return nil, r.Match(id, c.Ref, c.Key, c.Actor, int64(c.Amount))
	case "contest":
		return nil, r.Contest(id, c.Ref)
	case "resolve":
		return nil, r.Resolve(id, c.Ref, c.Actor)
	case "submit":
		return nil, r.Submit(id)
	case "void":
		return nil, r.Void(id)
	case "certify":
		return nil, r.Certify(id, c.Ref, c.Actor, peer)
	case "release":
		return nil, r.Release(id, c.Day)
	case "affiliation":
		m := r.Members[id]
		if m == nil {
			return nil, "missing"
		}
		return rows{id: row(m.Group, m.Book, m.Unit, m.Company, m.Share, m.Status)}, ""
	case "perimeter":
		p := r.Packs[id]
		if p == nil {
			return nil, "missing"
		}
		result := rows{}
		for key, m := range p.Perimeter {
			result[key] = row(m.Book, m.Company, m.Share, m.Rate)
		}
		return result, ""
	case "imports":
		p := r.Packs[id]
		if p == nil {
			return nil, "missing"
		}
		result := rows{}
		for key, v := range p.Imports {
			result[key] = row(v.Member, v.Agreement, v.Line, v.Delta, v.Converted, v.Owned)
		}
		return result, ""
	case "pair":
		p := r.Packs[id]
		if p == nil {
			return nil, "missing"
		}
		v := p.Imports[c.Ref]
		if v == nil {
			return nil, "missing"
		}
		return rows{c.Ref: row(v.Status, v.Source, v.Counterparty, v.Signer)}, ""
	case "report":
		totals, failure := r.Report(id)
		if failure != "" {
			return nil, failure
		}
		result := rows{}
		for key, t := range totals {
			result[key] = row(t.Exposure, t.Attributable, t.Eliminated, t.Reported)
		}
		return result, ""
	case "pack":
		p := r.Packs[id]
		if p == nil {
			return nil, "missing"
		}
		result := row(p.Group, p.Cut, p.Preparer, p.Status)
		if c.Version != 1 {
			result = row(result, p.ReleasedDay, p.Number)
		}
		return rows{id: result}, ""
	case "archive":
		g := r.Groups[id]
		if g == nil {
			return nil, "missing"
		}
		result := rows{}
		for _, pack := range g.Releases {
			p := r.Packs[pack]
			result[strconv.Itoa(p.Number)] = row(pack, p.Cut, p.ReleasedDay)
		}
		return result, ""
	case "variance":
		changes, failure := r.Variance(id, c.Ref)
		if failure != "" {
			return nil, failure
		}
		result := rows{}
		for key, change := range changes {
			result[key] = strconv.FormatInt(change, 10)
		}
		return result, ""
	default:
		return nil, "unknown"
	}
}
