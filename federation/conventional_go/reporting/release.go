package reporting

import (
	"strconv"

	"network/wire"
)

func (p *pack) certify(c wire.Command, officer string, call wire.Call) wire.Result {
	if p.Status != "submitted" {
		return result("conflict")
	}
	if c.Actor != officer {
		return result("denied")
	}
	first := ""
	for id := range p.Perimeter {
		if first == "" || id < first {
			first = id
		}
	}
	reply := contact(call, "charter", wire.Command{
		Op: "sign", ID: c.ID, Ref: c.Ref, Site: p.Perimeter[first].Unit, Actor: c.Actor,
		Key: "consolidation", Kind: "audit", Amount: max(1, len(p.Imports)),
	})
	if reply.Code != "ok" {
		return reply
	}
	p.Status = "signed"
	return result("ok")
}

func (s *consolidation) release(p *pack, g *group, c wire.Command) wire.Result {
	if p.Status != "signed" {
		return result("conflict")
	}
	if !date(c.Day) {
		return result("invalid")
	}
	if n := len(g.Releases); n > 0 && c.Day <= s.Packs[g.Releases[n-1]].ReleasedDay {
		return result("stale")
	}
	g.Releases = append(g.Releases, c.ID)
	p.Status, p.ReleasedDay, p.Number = "released", c.Day, len(g.Releases)
	return result("ok")
}

func (s *consolidation) archive(id string) wire.Result {
	g := s.Groups[id]
	if g == nil {
		return result("missing")
	}
	records := make(map[string]string)
	for _, packID := range g.Releases {
		p := s.Packs[packID]
		records[strconv.Itoa(p.Number)] = fields(packID, p.Cut, p.ReleasedDay)
	}
	return rows(records)
}

func (s *consolidation) variance(p *pack, ref string) wire.Result {
	if p.Status != "released" {
		return result("conflict")
	}
	prior := s.Packs[ref]
	if prior == nil {
		return result("missing")
	}
	if prior.Status != "released" {
		return result("conflict")
	}
	if prior.Group != p.Group {
		return result("mismatch")
	}
	if prior.Number >= p.Number {
		return result("stale")
	}
	changes := make(map[string]string)
	for id, t := range prior.Totals {
		changes[id] = strconv.Itoa(-t.reported())
	}
	for id, t := range p.Totals {
		changes[id] = strconv.Itoa(t.reported() - prior.Totals[id].reported())
	}
	return rows(changes)
}
