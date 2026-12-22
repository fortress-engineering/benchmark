package capital

type Assessment struct {
	Component                  string
	Month, NewValue, Remaining int
	Status                     string
	Loss                       int
}

func (r *Register) Assess(id, part, actor string, value, remaining int) string {
	if r.Assessments[id] != nil {
		return "duplicate"
	}
	p := r.Parts[part]
	if p == nil {
		return "missing"
	}
	if p.Status != "service" {
		return "conflict"
	}
	if _, posted := p.Entries[r.Month]; posted {
		return "posted"
	}
	if p.Pending != "" {
		return "pending"
	}
	if actor != r.Assets[p.Asset].Controller {
		return "denied"
	}
	if value < p.Residual || value > p.Book || remaining < 1 || remaining+p.Elapsed > 600 {
		return "invalid"
	}
	r.Assessments[id] = &Assessment{Component: part, Month: r.Month, NewValue: value, Remaining: remaining, Status: "proposed"}
	p.Pending = id
	return "ok"
}

func (r *Register) Decide(id, actor, kind string) string {
	a := r.Assessments[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "proposed" {
		return "conflict"
	}
	p := r.Parts[a.Component]
	if actor == r.Assets[p.Asset].Controller {
		return "separation"
	}
	switch kind {
	case "approve":
		a.Loss = p.Book - a.NewValue
		p.Impaired += a.Loss
		p.Book = a.NewValue
		p.Segment = Segment{Base: p.Book, Offset: p.Elapsed, Length: a.Remaining}
		p.Life = p.Elapsed + a.Remaining
		a.Status = "approved"
	case "reject":
		a.Status = "rejected"
	default:
		return "invalid"
	}
	p.Pending = ""
	return "ok"
}

type Sale struct {
	Month          int
	Actor          string
	Proceeds, Gain int
}

func (r *Register) Dispose(id, actor string, proceeds int) string {
	p := r.Parts[id]
	if p == nil {
		return "missing"
	}
	if !p.inUse() {
		return "conflict"
	}
	if _, posted := p.Entries[r.Month]; posted {
		return "posted"
	}
	if p.Pending != "" {
		return "pending"
	}
	a := r.Assets[p.Asset]
	if actor == a.Controller {
		return "separation"
	}
	if proceeds < 0 || proceeds > 1000000 {
		return "invalid"
	}
	p.Status = "disposed"
	p.Sale = &Sale{r.Month, actor, proceeds, proceeds - p.Book}
	for _, other := range r.Parts {
		if other.Asset == p.Asset && other.inUse() {
			return "ok"
		}
	}
	a.Status = "retired"
	return "ok"
}

func (r *Register) Sale(id string) (*Sale, string) {
	p := r.Parts[id]
	if p == nil {
		return nil, "missing"
	}
	if p.Sale == nil {
		return nil, "conflict"
	}
	return p.Sale, "ok"
}
