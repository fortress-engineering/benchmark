package reporting

import (
	"encoding/json"

	"network/wire"
)

type consolidation struct {
	Groups  map[string]*group
	Members map[string]*member
	Packs   map[string]*pack
}

type group struct {
	Officer, Currency string
	Releases          []string // pack IDs in release order
}

type member struct {
	Group, Book, Unit, Company, Status string
	Share                              int
}

type pack struct {
	Group, Cut, Preparer, Status string
	ReleasedDay, Number          int
	Perimeter                    map[string]*participant
	Imports                      map[string]*entry
	Totals                       map[string]totals
}

type participant struct {
	Book, Unit, Company string
	Share, Rate         int
}

// Consolidation freezes the group perimeter before importing a recognition cut.
func Consolidation(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var s consolidation
	if previous == nil {
		s.Groups = make(map[string]*group)
		s.Members = make(map[string]*member)
		s.Packs = make(map[string]*pack)
	} else {
		if err := json.Unmarshal(previous, &s); err != nil {
			panic(err)
		}
		if s.Groups == nil || s.Members == nil || s.Packs == nil {
			panic("invalid consolidation snapshot")
		}
	}
	return finish(previous, &s, s.execute(c, call))
}

func (s *consolidation) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "group":
		if s.Groups[c.ID] != nil {
			return result("duplicate")
		}
		s.Groups[c.ID] = &group{Officer: c.Actor, Currency: c.Kind}
		return result("ok")
	case "member":
		return s.enroll(c, call)
	case "exclude", "reinstate", "stake", "affiliation":
		return s.membership(c)
	case "open":
		return s.openPack(c)
	case "archive":
		return s.archive(c.ID)
	case "rate", "perimeter", "gather", "imports", "classify", "match", "contest", "resolve", "pair",
		"submit", "report", "void", "certify", "release", "pack", "variance":
		p := s.Packs[c.ID]
		if p == nil {
			return result("missing")
		}
		return s.process(p, c, call)
	default:
		return result("unknown")
	}
}

func (s *consolidation) enroll(c wire.Command, call wire.Call) wire.Result {
	if s.Members[c.ID] != nil {
		return result("duplicate")
	}
	if s.Groups[c.Ref] == nil {
		return result("missing")
	}
	for _, m := range s.Members {
		if m.Group == c.Ref && m.Book == c.Key {
			return result("duplicate")
		}
	}
	if c.Amount < 1 || c.Amount > 10_000 {
		return result("invalid")
	}
	owner, reply := lookup(call, "recognition", "owner", c.Key)
	if reply.Code != "ok" {
		return reply
	}
	if len(owner) != 4 {
		return result("invalid")
	}
	s.Members[c.ID] = &member{
		Group: c.Ref, Book: c.Key, Unit: owner[0], Company: owner[1], Status: "active", Share: c.Amount,
	}
	return result("ok")
}

func (s *consolidation) membership(c wire.Command) wire.Result {
	m := s.Members[c.ID]
	if m == nil {
		return result("missing")
	}
	switch c.Op {
	case "affiliation":
		return row(c.ID, m.Group, m.Book, m.Unit, m.Company, m.Share, m.Status)
	case "stake":
		if c.Amount < 1 || c.Amount > 10_000 {
			return result("invalid")
		}
		m.Share = c.Amount
	case "exclude":
		if m.Status != "active" {
			return result("conflict")
		}
		m.Status = "excluded"
	case "reinstate":
		if m.Status != "excluded" {
			return result("conflict")
		}
		m.Status = "active"
	}
	return result("ok")
}

func (s *consolidation) openPack(c wire.Command) wire.Result {
	if s.Packs[c.ID] != nil {
		return result("duplicate")
	}
	g := s.Groups[c.Ref]
	if g == nil {
		return result("missing")
	}
	for _, p := range s.Packs {
		if p.Group == c.Ref && p.Cut == c.Key && p.Status != "void" {
			return result("duplicate")
		}
	}
	if c.Actor == g.Officer {
		return result("separation")
	}
	perimeter := make(map[string]*participant)
	for id, m := range s.Members {
		if m.Group == c.Ref && m.Status == "active" {
			perimeter[id] = &participant{Book: m.Book, Unit: m.Unit, Company: m.Company, Share: m.Share}
		}
	}
	if len(perimeter) == 0 {
		return result("empty")
	}
	s.Packs[c.ID] = &pack{Group: c.Ref, Cut: c.Key, Preparer: c.Actor, Status: "collecting", Perimeter: perimeter}
	return result("ok")
}

func (s *consolidation) process(p *pack, c wire.Command, call wire.Call) wire.Result {
	g := s.Groups[p.Group]
	switch c.Op {
	case "pack":
		if c.Version == 1 {
			return row(c.ID, p.Group, p.Cut, p.Preparer, p.Status)
		}
		return row(c.ID, p.Group, p.Cut, p.Preparer, p.Status, p.ReleasedDay, p.Number)
	case "perimeter":
		records := make(map[string]string)
		for id, m := range p.Perimeter {
			records[id] = fields(m.Book, m.Company, m.Share, m.Rate)
		}
		return rows(records)
	case "rate":
		if p.Status != "collecting" {
			return result("conflict")
		}
		m := p.Perimeter[c.Ref]
		if m == nil {
			return result("missing")
		}
		if c.Amount < 1 || c.Amount > 50_000 {
			return result("invalid")
		}
		m.Rate = c.Amount
	case "gather":
		return p.gather(call)
	case "imports":
		records := make(map[string]string)
		for id, e := range p.Imports {
			records[id] = fields(e.Member, e.Agreement, e.Line, e.Delta, e.Converted, e.Owned)
		}
		return rows(records)
	case "classify", "match", "contest", "resolve", "pair":
		return p.matching(c, g.Officer, call)
	case "submit":
		return p.submit()
	case "report":
		return p.report()
	case "void":
		if p.Status != "collecting" && p.Status != "gathered" {
			return result("conflict")
		}
		p.Status = "void"
	case "certify":
		return p.certify(c, g.Officer, call)
	case "release":
		return s.release(p, g, c)
	case "variance":
		return s.variance(p, c.Ref)
	}
	return result("ok")
}
