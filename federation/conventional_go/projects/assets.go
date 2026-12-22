package projects

import (
	"encoding/json"
	"fmt"
	"strconv"

	"network/wire"
)

type register struct {
	Month       int
	Assets      map[string]*asset
	Parts       map[string]*component
	Assessments map[string]*assessment
	Seals       map[string]statement
}

type asset struct {
	Project, Company, Unit, Controller, Status string
	Cost, Allocated, Commission                int
}

type component struct {
	Asset, Status, Pending               string
	Cost, Residual, Life                 int
	Book, Elapsed, Accumulated, Impaired int
	Segment                              segment
	Entries                              map[int]entry
	Sale                                 sale
}

// Assets handles one command for the fixed asset register.
func Assets(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var r register
	if previous == nil {
		r = register{
			Month: 1, Assets: make(map[string]*asset), Parts: make(map[string]*component),
			Assessments: make(map[string]*assessment), Seals: make(map[string]statement),
		}
	} else if json.Unmarshal(previous, &r) != nil || r.Month < 1 || r.Month > 1200 ||
		r.Assets == nil || r.Parts == nil || r.Assessments == nil || r.Seals == nil {
		panic("invalid assets snapshot")
	}
	return finish(previous, &r, r.handle(c, call))
}

func (r *register) handle(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "acquire":
		return r.acquire(c, call)
	case "component":
		return r.allocate(c)
	case "activate":
		return r.activate(c, call)
	case "register":
		a := r.Assets[c.ID]
		if a == nil {
			return code("missing")
		}
		return row(c.ID, fmt.Sprintf("%s:%s:%s:%d:%s:%s:%d", a.Project, a.Company, a.Unit,
			a.Cost, a.Controller, a.Status, a.Commission))
	case "remove", "part", "charge", "undo", "detail", "schedule", "dispose", "sale":
		return r.part(c)
	case "assess":
		return r.assess(c)
	case "decide", "assessment":
		return r.review(c)
	case "close":
		return r.close(c.ID)
	case "statement":
		s, ok := r.Seals[c.ID]
		if !ok {
			return code("missing")
		}
		return row(c.ID, fmt.Sprintf("%d:%d:%d:%d:%d:%d", s.Month, s.Gross, s.Expense, s.Loss, s.Carrying, s.Gain))
	case "current":
		return row("month", strconv.Itoa(r.Month))
	default:
		return code("unknown")
	}
}

func (r *register) acquire(c wire.Command, call wire.Call) wire.Result {
	if r.Assets[c.ID] != nil {
		return code("duplicate")
	}
	for _, a := range r.Assets {
		if a.Project == c.Ref {
			return code("duplicate")
		}
	}
	cert, result := fact(call, "project", "certificate", c.Ref, 7)
	if result.Code != "ok" {
		return result
	}
	if c.Actor == cert[6] {
		return code("separation")
	}
	cost := number(cert[5])
	if cost <= 0 {
		return code("empty")
	}
	r.Assets[c.ID] = &asset{
		Project: c.Ref, Company: cert[0], Unit: cert[1],
		Controller: c.Actor, Cost: cost, Status: "building",
	}
	return code("ok")
}

func (r *register) allocate(c wire.Command) wire.Result {
	if r.Parts[c.ID] != nil {
		return code("duplicate")
	}
	a := r.Assets[c.Ref]
	if a == nil {
		return code("missing")
	}
	if a.Status != "building" {
		return code("conflict")
	}
	if c.Amount < 1 || c.Amount > 1000000 || c.Tax < 0 || c.Tax >= c.Amount || c.Units < 1 || c.Units > 600 {
		return code("invalid")
	}
	if a.Allocated+c.Amount > a.Cost {
		return code("excess")
	}
	a.Allocated += c.Amount
	r.Parts[c.ID] = &component{
		Asset: c.Ref, Cost: c.Amount, Residual: c.Tax, Life: c.Units,
		Status: "staged", Entries: make(map[int]entry),
	}
	return code("ok")
}

func (r *register) activate(c wire.Command, call wire.Call) wire.Result {
	a := r.Assets[c.ID]
	if a == nil {
		return code("missing")
	}
	if a.Status != "building" {
		return code("conflict")
	}
	if a.Allocated != a.Cost {
		return code("incomplete")
	}
	if c.Actor == a.Controller {
		return code("separation")
	}
	result := peer(call, "charter", wire.Command{
		Op: "sign", ID: c.ID, Ref: c.Key, Actor: c.Actor, Site: a.Unit,
		Key: "assets", Kind: "procure", Amount: a.Cost,
	})
	if result.Code != "ok" {
		return result
	}
	a.Status, a.Commission = "active", r.Month
	for _, part := range r.Parts {
		if part.Asset == c.ID && part.Status == "staged" {
			part.Status, part.Book = "service", part.Cost
			part.Segment = segment{Base: part.Cost}
		}
	}
	return code("ok")
}

func (r *register) part(c wire.Command) wire.Result {
	p := r.Parts[c.ID]
	if p == nil {
		return code("missing")
	}
	a := r.Assets[p.Asset]
	switch c.Op {
	case "remove":
		if p.Status != "staged" {
			return code("conflict")
		}
		a.Allocated -= p.Cost
		p.Status = "removed"
		return code("ok")
	case "part":
		value := fmt.Sprintf("%s:%d:%d:%d:%s:%d:%d", p.Asset, p.Cost, p.Residual, p.Life, p.Status, p.Book, p.Elapsed)
		if c.Version != 1 {
			value += fmt.Sprintf(":%d:%d", p.Accumulated, p.Impaired)
		}
		return row(c.ID, value)
	case "detail":
		if c.Day < 1 || c.Day > 1200 {
			return code("invalid")
		}
		e, ok := p.Entries[c.Day]
		if !ok {
			return code("missing")
		}
		return row(c.ID, fmt.Sprintf("%d:%d:%d", e.Opening, e.Charge, e.Closing))
	case "sale":
		if p.Status != "disposed" {
			return code("conflict")
		}
		sale := p.Sale
		return row(c.ID, fmt.Sprintf("%d:%s:%d:%d", sale.Month, sale.Actor, sale.Proceeds, sale.Gain))
	case "charge":
		return p.charge(r.Month)
	case "undo":
		return p.undo(r.Month, c.Actor, a.Controller)
	case "schedule":
		return p.schedule(r.Month)
	case "dispose":
		return r.dispose(c, p, a)
	default:
		return code("unknown")
	}
}
