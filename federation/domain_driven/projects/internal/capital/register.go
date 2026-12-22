// Package capital owns commissioning, useful lives, valuation and period seals.
package capital

type Register struct {
	Month  int
	Assets map[string]*Asset
	Seals  map[string]Statement
}

func NewRegister() Register {
	return Register{Month: 1, Assets: make(map[string]*Asset), Seals: make(map[string]Statement)}
}

type Certificate struct {
	Company, Unit, Manager string
	Actual                 int
}

type Asset struct {
	Project, Company, Unit, Controller, Status string
	Cost, Commission                           int
	Parts                                      map[string]*Component
}

type Component struct {
	Cost, Residual, Life                 int
	Status                               string
	Book, Elapsed, Accumulated, Impaired int
	Segment                              Segment
	Charges                              map[int]Entry
	Assessments                          map[string]*Assessment
	Sale                                 *Disposition
}

func (r *Register) Acquire(id, project, actor string, certify func(string) (Certificate, string)) string {
	if r.Assets[id] != nil {
		return "duplicate"
	}
	for _, a := range r.Assets {
		if a.Project == project {
			return "duplicate"
		}
	}
	cert, code := certify(project)
	if code != "ok" {
		return code
	}
	if actor == cert.Manager {
		return "separation"
	}
	if cert.Actual <= 0 {
		return "empty"
	}
	r.Assets[id] = &Asset{Project: project, Company: cert.Company, Unit: cert.Unit, Controller: actor, Status: "building", Cost: cert.Actual, Parts: make(map[string]*Component)}
	return "ok"
}

func (r *Register) Part(id string) (string, *Asset, *Component) {
	for key, a := range r.Assets {
		if c := a.Parts[id]; c != nil {
			return key, a, c
		}
	}
	return "", nil, nil
}

func (a *Asset) allocation() int {
	total := 0
	for _, c := range a.Parts {
		if c.Status != "removed" {
			total += c.Cost
		}
	}
	return total
}

func (r *Register) Stage(id, ref string, cost, residual, life int) string {
	if _, _, c := r.Part(id); c != nil {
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
	if a.allocation()+cost > a.Cost {
		return "excess"
	}
	a.Parts[id] = &Component{Cost: cost, Residual: residual, Life: life, Status: "staged", Charges: make(map[int]Entry), Assessments: make(map[string]*Assessment)}
	return "ok"
}

func (c *Component) Remove() string {
	if c == nil {
		return "missing"
	}
	if c.Status != "staged" {
		return "conflict"
	}
	c.Status = "removed"
	return "ok"
}

func (a *Asset) Activate(actor string, month int, authorize func(string, int) string) string {
	if a == nil {
		return "missing"
	}
	if a.Status != "building" {
		return "conflict"
	}
	if a.allocation() != a.Cost {
		return "incomplete"
	}
	if actor == a.Controller {
		return "separation"
	}
	if code := authorize(a.Unit, a.Cost); code != "ok" {
		return code
	}
	a.Status, a.Commission = "active", month
	for _, c := range a.Parts {
		if c.Status == "staged" {
			c.Status = "service"
			c.beginSegment(c.Cost, c.Life)
		}
	}
	return "ok"
}
