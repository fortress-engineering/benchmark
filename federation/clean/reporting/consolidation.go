package reporting

import (
	"strconv"

	"network/group/reporting/domain"
	"network/group/reporting/usecase"
	"network/wire"
)

func groupCommand(g usecase.Consolidation, c wire.Command) wire.Result {
	switch c.Op {
	case "group":
		return result(g.Group(c.ID, c.Actor, c.Kind))
	case "member":
		return result(g.Member(c.ID, c.Ref, c.Key, c.Amount))
	case "exclude", "reinstate", "stake", "affiliation":
		m := g.Members[c.ID]
		if m == nil {
			return result(domain.Missing)
		}
		switch c.Op {
		case "exclude":
			return result(m.Exclude())
		case "reinstate":
			return result(m.Reinstate())
		case "stake":
			return result(m.Stake(c.Amount))
		}
		return row(c.ID, m.Group, m.Book, m.Unit, m.Company, m.Share, m.Status)
	case "open":
		return result(g.Open(c.ID, c.Ref, c.Key, c.Actor))
	case "archive":
		releases, err := g.Archive(c.ID)
		if err != "" {
			return result(err)
		}
		data := make(map[string]string, len(releases))
		for number, r := range releases {
			data[strconv.Itoa(number)] = fields(r.Pack, r.Cut, r.Day)
		}
		return rows(data)
	case "rate", "perimeter", "gather", "imports", "classify", "match", "contest", "resolve",
		"pair", "submit", "report", "void", "certify", "release", "pack", "variance":
		p, err := g.Pack(c.ID)
		if err != "" {
			return result(err)
		}
		return packCommand(p, c)
	default:
		return result("unknown")
	}
}

func packCommand(p usecase.ReportingPack, c wire.Command) wire.Result {
	switch c.Op {
	case "rate":
		return result(p.Rate(c.Ref, c.Amount))
	case "gather":
		return result(p.Gather())
	case "classify":
		return result(p.Classify(c.Ref))
	case "match":
		return result(p.Match(c.Ref, c.Key, c.Actor, c.Amount))
	case "contest":
		return result(p.Contest(c.Ref))
	case "resolve":
		return result(p.Resolve(c.Ref, c.Actor))
	case "submit":
		return result(p.Submit())
	case "void":
		return result(p.Void())
	case "certify":
		return result(p.Certify(c.Ref, c.Actor))
	case "release":
		return result(p.Release(c.Day))
	case "pack":
		values := []any{p.Group, p.Cut, p.Preparer, p.Status}
		if c.Version != 1 {
			values = append(values, p.ReleasedDay, p.Number)
		}
		return row(c.ID, values...)
	case "pair":
		item := p.Imports[c.Ref]
		if item == nil {
			return result(domain.Missing)
		}
		return row(c.Ref, item.Status, item.Source, item.Counterparty, item.Signer)
	case "perimeter":
		data := make(map[string]string, len(p.Perimeter))
		for id, m := range p.Perimeter {
			data[id] = fields(m.Book, m.Company, m.Share, m.Rate)
		}
		return rows(data)
	case "imports":
		data := make(map[string]string, len(p.Imports))
		for id, e := range p.Imports {
			data[id] = fields(e.Member, e.Agreement, e.Line, e.Delta, e.Converted, e.Owned)
		}
		return rows(data)
	case "report":
		totals, err := p.Report()
		if err != "" {
			return result(err)
		}
		data := make(map[string]string, len(totals))
		for company, t := range totals {
			data[company] = fields(t.Exposure, t.Attributable, t.Eliminated, t.Reported())
		}
		return rows(data)
	case "variance":
		changes, err := p.Variance(c.Ref)
		if err != "" {
			return result(err)
		}
		data := make(map[string]string, len(changes))
		for company, delta := range changes {
			data[company] = strconv.Itoa(delta)
		}
		return rows(data)
	default:
		return result("unknown")
	}
}
