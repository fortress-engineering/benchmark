// Package capital manages the fixed asset register and the posting calendar.
// The certificate and signature ports expose only facts needed to commission.
package capital

type Register struct {
	Month       int
	Assets      map[string]*Asset
	Parts       map[string]*Part
	Assessments map[string]*Assessment
	Seals       map[string]*Statement
}

func New() *Register {
	return &Register{Month: 1, Assets: make(map[string]*Asset), Parts: make(map[string]*Part),
		Assessments: make(map[string]*Assessment), Seals: make(map[string]*Statement)}
}

type Asset struct {
	Project, Company, Unit string
	Cost                   int
	Controller, Status     string
	Commission             int
}

type Part struct {
	Asset                                string
	Cost, Residual, Life                 int
	Status                               string
	Book, Elapsed, Accumulated, Impaired int
	Segment                              Segment
	Entries                              map[int]Entry
	Pending                              string
	Sale                                 *Sale
}

type Certificate struct {
	Company, Unit, Manager string
	Actual                 int
}

type Certificates interface {
	Certificate(project string) (Certificate, string)
}

type CommissionAuthority interface {
	SignCommission(id, actor, mandate, unit string, amount int) string
}

func (r *Register) Acquire(id, project, controller string, source Certificates) string {
	if r.Assets[id] != nil {
		return "duplicate"
	}
	for _, a := range r.Assets {
		if a.Project == project {
			return "duplicate"
		}
	}
	cert, code := source.Certificate(project)
	if code != "ok" {
		return code
	}
	if controller == cert.Manager {
		return "separation"
	}
	if cert.Actual <= 0 {
		return "empty"
	}
	r.Assets[id] = &Asset{Project: project, Company: cert.Company, Unit: cert.Unit, Cost: cert.Actual, Controller: controller, Status: "building"}
	return "ok"
}

func (r *Register) allocation(asset string) int {
	total := 0
	for _, part := range r.Parts {
		if part.Asset == asset && part.Status == "staged" {
			total += part.Cost
		}
	}
	return total
}

func (r *Register) Component(id, asset string, cost, residual, life int) string {
	if r.Parts[id] != nil {
		return "duplicate"
	}
	a := r.Assets[asset]
	if a == nil {
		return "missing"
	}
	if a.Status != "building" {
		return "conflict"
	}
	if cost < 1 || cost > 1000000 || residual < 0 || residual >= cost || life < 1 || life > 600 {
		return "invalid"
	}
	if cost+r.allocation(asset) > a.Cost {
		return "excess"
	}
	r.Parts[id] = &Part{Asset: asset, Cost: cost, Residual: residual, Life: life, Status: "staged"}
	return "ok"
}

func (r *Register) Remove(id string) string {
	p := r.Parts[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "staged" {
		return "conflict"
	}
	p.Status = "removed"
	return "ok"
}

func (r *Register) Activate(id, actor, mandate string, authority CommissionAuthority) string {
	a := r.Assets[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "building" {
		return "conflict"
	}
	if r.allocation(id) != a.Cost {
		return "incomplete"
	}
	if a.Controller == actor {
		return "separation"
	}
	if code := authority.SignCommission(id, actor, mandate, a.Unit, a.Cost); code != "ok" {
		return code
	}
	a.Status, a.Commission = "active", r.Month
	for _, p := range r.Parts {
		if p.Asset == id && p.Status == "staged" {
			p.Status, p.Book = "service", p.Cost
			p.Segment = Segment{Base: p.Cost, Length: p.Life}
			p.Entries = make(map[int]Entry)
		}
	}
	return "ok"
}

func (p *Part) inUse() bool {
	return p.Status == "service" || p.Status == "mature"
}
