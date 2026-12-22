package domain

const LastAssuranceDay = 365000

type Exposure struct {
	SKU, Status             string
	Consumed, Good, Stocked int
}

type Incident struct {
	Lot, SKU, Severity, Reporter, Status, Coordinator string
	Opened, Deadline, Cap, Scope                      int
	Jobs                                              map[string]Exposure
}

func NewIncident(lot, sku, severity, reporter string, today int) (*Incident, Fault) {
	switch severity {
	case "advisory", "major", "critical":
	default:
		return nil, Invalid
	}
	return &Incident{Lot: lot, SKU: sku, Severity: severity, Reporter: reporter, Opened: today, Status: "investigating"}, ""
}

// Only placement contributes to the limit, even though every matching job
// is part of the evidence. Subsequent production is outside this incident.
func (i *Incident) Capture(trace map[string]Exposure) Fault {
	if i.Jobs != nil {
		return Conflict
	}
	jobs := make(map[string]Exposure)
	total := 0
	for id, job := range trace {
		if job.SKU == i.SKU {
			jobs[id] = job
			total += job.Stocked
		}
	}
	if total == 0 {
		return "unexposed"
	}
	i.Jobs, i.Scope = jobs, total
	return ""
}

func (i *Incident) Review(actor string, dismiss bool, cap, deadline, today int) Fault {
	if i.Status != "investigating" {
		return Conflict
	}
	if actor == i.Reporter {
		return Forbidden
	}
	if dismiss {
		i.Status = "dismissed"
		return ""
	}
	if cap <= 0 || cap > 100000 || deadline < today || deadline > LastAssuranceDay {
		return Invalid
	}
	i.Status, i.Coordinator, i.Cap, i.Deadline = "active", actor, cap, deadline
	return ""
}

func (i Incident) Independent(actor string) bool {
	return actor != i.Coordinator && actor != i.Reporter
}

type StockHold struct {
	Incident, Site, Status, Decision, Inspector string
	Units                                       int
}

func (i Incident) RequestHold(id, site string, units, free int) (*StockHold, Fault) {
	if i.Status != "active" {
		return nil, Conflict
	}
	if i.Severity == "advisory" {
		return nil, "excluded"
	}
	if units <= 0 || units > 10000 {
		return nil, Invalid
	}
	if units > free {
		return nil, "excess"
	}
	return &StockHold{Incident: id, Site: site, Units: units, Status: "requested"}, ""
}

func (h *StockHold) Grade(i Incident, actor, decision string) Fault {
	if h.Status != "held" {
		return Conflict
	}
	if !i.Independent(actor) {
		return Forbidden
	}
	if decision != "destroy" && (decision != "release" || i.Severity == "critical") {
		return Invalid
	}
	h.Decision, h.Inspector, h.Status = decision, actor, "graded"
	return ""
}
