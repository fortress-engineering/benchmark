package projects

import (
	"fmt"

	"network/wire"
)

type assessment struct {
	Component, Status             string
	Month, Value, Remaining, Loss int
}

type sale struct {
	Actor                 string
	Month, Proceeds, Gain int
}

func (r *register) assess(c wire.Command) wire.Result {
	if r.Assessments[c.ID] != nil {
		return code("duplicate")
	}
	p := r.Parts[c.Ref]
	if p == nil {
		return code("missing")
	}
	if p.Status != "service" {
		return code("conflict")
	}
	if _, posted := p.Entries[r.Month]; posted {
		return code("posted")
	}
	if p.Pending != "" {
		return code("pending")
	}
	if c.Actor != r.Assets[p.Asset].Controller {
		return code("denied")
	}
	if c.Amount < p.Residual || c.Amount > p.Book || c.Units < 1 || c.Units+p.Elapsed > 600 {
		return code("invalid")
	}
	p.Pending = c.ID
	r.Assessments[c.ID] = &assessment{
		Component: c.Ref, Month: r.Month, Value: c.Amount, Remaining: c.Units, Status: "proposed",
	}
	return code("ok")
}

func (r *register) review(c wire.Command) wire.Result {
	v := r.Assessments[c.ID]
	if v == nil {
		return code("missing")
	}
	if c.Op == "assessment" {
		return row(c.ID, fmt.Sprintf("%s:%d:%d:%d:%s:%d", v.Component, v.Month, v.Value, v.Remaining, v.Status, v.Loss))
	}
	if v.Status != "proposed" {
		return code("conflict")
	}
	p := r.Parts[v.Component]
	if c.Actor == r.Assets[p.Asset].Controller {
		return code("separation")
	}
	switch c.Kind {
	case "reject":
		v.Status = "rejected"
	case "approve":
		v.Status, v.Loss = "approved", p.Book-v.Value
		p.Impaired += v.Loss
		p.Book, p.Life = v.Value, p.Elapsed+v.Remaining
		p.Segment = segment{Base: p.Book, StartElapsed: p.Elapsed}
	default:
		return code("invalid")
	}
	p.Pending = ""
	return code("ok")
}

func (r *register) dispose(c wire.Command, p *component, a *asset) wire.Result {
	if p.Status != "service" && p.Status != "mature" {
		return code("conflict")
	}
	if _, posted := p.Entries[r.Month]; posted {
		return code("posted")
	}
	if p.Pending != "" {
		return code("pending")
	}
	if c.Actor == a.Controller {
		return code("separation")
	}
	if c.Amount < 0 || c.Amount > 1000000 {
		return code("invalid")
	}
	p.Sale = sale{Month: r.Month, Actor: c.Actor, Proceeds: c.Amount, Gain: c.Amount - p.Book}
	p.Status = "disposed"
	for _, other := range r.Parts {
		if other.Asset == p.Asset && other.Status != "removed" && other.Status != "disposed" {
			return code("ok")
		}
	}
	a.Status = "retired"
	return code("ok")
}
