package capital

type Assessment struct {
	Component, Status                string
	Month, NewValue, Remaining, Loss int
}

func (r *Register) Assessment(id string) (*Asset, *Assessment) {
	for _, a := range r.Assets {
		for _, c := range a.Parts {
			if v := c.Assessments[id]; v != nil {
				return a, v
			}
		}
	}
	return nil, nil
}

func (c *Component) pending() bool {
	for _, v := range c.Assessments {
		if v.Status == "proposed" {
			return true
		}
	}
	return false
}

func (c *Component) openForChange(month int) string {
	if _, posted := c.Charges[month]; posted {
		return "posted"
	}
	if c.pending() {
		return "pending"
	}
	return "ok"
}

func (r *Register) Assess(id, ref, actor string, value, months int) string {
	if _, v := r.Assessment(id); v != nil {
		return "duplicate"
	}
	_, a, c := r.Part(ref)
	if c == nil {
		return "missing"
	}
	if c.Status != "service" {
		return "conflict"
	}
	if code := c.openForChange(r.Month); code != "ok" {
		return code
	}
	if actor != a.Controller {
		return "denied"
	}
	if value < c.Residual || value > c.Book || months < 1 || months > 600-c.Elapsed {
		return "invalid"
	}
	c.Assessments[id] = &Assessment{Component: ref, Status: "proposed", Month: r.Month, NewValue: value, Remaining: months}
	return "ok"
}

func (r *Register) Decide(id, actor, kind string) string {
	a, v := r.Assessment(id)
	if v == nil {
		return "missing"
	}
	if v.Status != "proposed" {
		return "conflict"
	}
	if actor == a.Controller {
		return "separation"
	}
	if kind == "reject" {
		v.Status = "rejected"
		return "ok"
	}
	if kind != "approve" {
		return "invalid"
	}
	c := a.Parts[v.Component]
	v.Status, v.Loss = "approved", c.Book-v.NewValue
	c.Impaired += v.Loss
	c.beginSegment(v.NewValue, v.Remaining)
	return "ok"
}

type Disposition struct {
	Month          int
	Actor          string
	Proceeds, Gain int
}

func (a *Asset) Dispose(id, actor string, amount, month int) string {
	if a == nil || a.Parts[id] == nil {
		return "missing"
	}
	c := a.Parts[id]
	if !c.inUse() {
		return "conflict"
	}
	if code := c.openForChange(month); code != "ok" {
		return code
	}
	if actor == a.Controller {
		return "separation"
	}
	if amount < 0 || amount > 1000000 {
		return "invalid"
	}
	c.Sale = &Disposition{Month: month, Actor: actor, Proceeds: amount, Gain: amount - c.Book}
	c.Status = "disposed"
	for _, other := range a.Parts {
		if other.inUse() {
			return "ok"
		}
	}
	a.Status = "retired"
	return "ok"
}
