package application

import "network/group/projects/internal/equipment"

type Certificate struct {
	Company, Unit, Manager string
	Actual                 int
}

type Commissioning interface {
	Certificate(project string) (Certificate, string)
	SignAsset(id, actor, mandate, unit string, cost int) string
}

type Register struct {
	Month       int
	Assets      map[string]*equipment.Asset
	Parts       map[string]*equipment.Component
	Assessments map[string]*equipment.Assessment
	Statements  map[string]equipment.Statement
}

func NewRegister() Register {
	return Register{Month: 1, Assets: map[string]*equipment.Asset{}, Parts: map[string]*equipment.Component{}, Assessments: map[string]*equipment.Assessment{}, Statements: map[string]equipment.Statement{}}
}

func (r *Register) Acquire(id, project, actor string, gateway Commissioning) string {
	if r.Assets[id] != nil {
		return "duplicate"
	}
	for _, a := range r.Assets {
		if a.Project == project {
			return "duplicate"
		}
	}
	cert, reason := gateway.Certificate(project)
	if reason != "" {
		return reason
	}
	if actor == cert.Manager {
		return "separation"
	}
	if cert.Actual <= 0 {
		return "empty"
	}
	r.Assets[id] = &equipment.Asset{Project: project, Company: cert.Company, Unit: cert.Unit, Cost: cert.Actual, Controller: actor, Status: "building"}
	return ""
}

func (r *Register) Component(id, ref string, cost, residual, life int) string {
	if r.Parts[id] != nil {
		return "duplicate"
	}
	a := r.Assets[ref]
	if a == nil {
		return "missing"
	}
	if a.Status != "building" {
		return "conflict"
	}
	if cost < 1 || cost > 1000000 || residual < 0 || residual >= cost || life < 1 || life > 600 {
		return "invalid"
	}
	if a.Allocated+cost > a.Cost {
		return "excess"
	}
	r.Parts[id] = &equipment.Component{Asset: ref, Cost: cost, Residual: residual, Life: life, Status: "staged"}
	a.Parts = append(a.Parts, id)
	a.Allocated += cost
	return ""
}

func (r *Register) Remove(id string) string {
	part := r.Parts[id]
	if part == nil {
		return "missing"
	}
	if part.Status != "staged" {
		return "conflict"
	}
	part.Status = "removed"
	r.Assets[part.Asset].Allocated -= part.Cost
	return ""
}

func (r *Register) Activate(id, actor, mandate string, gateway Commissioning) string {
	a := r.Assets[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "building" {
		return "conflict"
	}
	if a.Allocated != a.Cost {
		return "incomplete"
	}
	if actor == a.Controller {
		return "separation"
	}
	if reason := gateway.SignAsset(id, actor, mandate, a.Unit, a.Cost); reason != "" {
		return reason
	}
	a.Status, a.Commission = "active", r.Month
	for _, key := range a.Parts {
		part := r.Parts[key]
		if part.Status == "staged" {
			part.Commission()
		}
	}
	return ""
}

func (r *Register) Charge(id string) string {
	part := r.Parts[id]
	if part == nil {
		return "missing"
	}
	return part.Charge(r.Month)
}

func (r *Register) Undo(id, actor string) string {
	part := r.Parts[id]
	if part == nil {
		return "missing"
	}
	return part.Undo(r.Month, actor, r.Assets[part.Asset].Controller)
}

func (r *Register) Close(id string) string {
	if _, exists := r.Statements[id]; exists {
		return "duplicate"
	}
	seal, reason := equipment.Seal(r.Month, r.Parts, r.Assessments)
	if reason != "" {
		return reason
	}
	r.Statements[id] = seal
	r.Month++
	return ""
}

func (r *Register) Assess(id, ref, actor string, value, remaining int) string {
	if r.Assessments[id] != nil {
		return "duplicate"
	}
	part := r.Parts[ref]
	if part == nil {
		return "missing"
	}
	review := &equipment.Assessment{Component: ref, Month: r.Month, Value: value, Remaining: remaining}
	if reason := part.Propose(review, actor, r.Assets[part.Asset].Controller); reason != "" {
		return reason
	}
	r.Assessments[id] = review
	return ""
}

func (r *Register) Decide(id, actor, decision string) string {
	review := r.Assessments[id]
	if review == nil {
		return "missing"
	}
	part := r.Parts[review.Component]
	return review.Decide(part, actor, r.Assets[part.Asset].Controller, decision)
}

func (r *Register) Dispose(id, actor string, proceeds int) string {
	part := r.Parts[id]
	if part == nil {
		return "missing"
	}
	a := r.Assets[part.Asset]
	if reason := part.Dispose(r.Month, proceeds, actor, a.Controller); reason != "" {
		return reason
	}
	for _, key := range a.Parts {
		if r.Parts[key].InUse() {
			return ""
		}
	}
	a.Status = "retired"
	return ""
}

func (r *Register) Schedule(id string) (map[int]int, string) {
	part := r.Parts[id]
	if part == nil {
		return nil, "missing"
	}
	if !part.InUse() {
		return nil, "conflict"
	}
	return part.Schedule(r.Month), ""
}

func (r *Register) Sale(id string) (equipment.Sale, string) {
	part := r.Parts[id]
	if part == nil {
		return equipment.Sale{}, "missing"
	}
	if part.Status != "disposed" {
		return equipment.Sale{}, "conflict"
	}
	return part.Sale, ""
}
