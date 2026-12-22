package containment

import "network/decision"

type Warehouse interface {
	Reserve(id, site, sku string, units int) decision.Code
	Dispose(id string, destroy bool) decision.Code
}

type Hold struct {
	Incident, Site, Status, Decision, Inspector string
	Units                                       int
}

func (r Register) Request(id, ref, site string, units, today int) decision.Code {
	if r.Holds[id] != nil {
		return decision.Duplicate
	}
	i := r.Incidents[ref]
	if d := i.Require("active"); d != decision.OK {
		return d
	}
	if i.Severity == "advisory" {
		return "excluded"
	}
	if units < 1 || units > 10000 {
		return decision.Invalid
	}
	if units > r.Compliance(ref, today).Free {
		return "excess"
	}
	r.Holds[id] = &Hold{Incident: ref, Site: site, Units: units, Status: "requested"}
	return decision.OK
}

func (r Register) Isolate(id string, w Warehouse) decision.Code {
	h := r.Holds[id]
	if h == nil {
		return decision.Missing
	}
	if h.Status == "held" {
		return decision.OK
	}
	if h.Status != "requested" {
		return decision.Conflict
	}
	if d := w.Reserve(id, h.Site, r.Incidents[h.Incident].SKU, h.Units); d != decision.OK {
		return d
	}
	h.Status = "held"
	return decision.OK
}

func (r Register) Grade(id, actor, kind string) decision.Code {
	h := r.Holds[id]
	if h == nil {
		return decision.Missing
	}
	if h.Status != "held" {
		return decision.Conflict
	}
	i := r.Incidents[h.Incident]
	if actor == i.Reporter || actor == i.Coordinator {
		return decision.Forbidden
	}
	if kind != "destroy" && (kind != "release" || i.Severity == "critical") {
		return decision.Invalid
	}
	h.Decision, h.Inspector, h.Status = kind, actor, "graded"
	return decision.OK
}

func (r Register) Dispose(id string, w Warehouse) decision.Code {
	h := r.Holds[id]
	if h == nil {
		return decision.Missing
	}
	if h.Status == "resolved" {
		return decision.OK
	}
	if h.Status != "graded" {
		return decision.Conflict
	}
	if d := w.Dispose(id, h.Decision == "destroy"); d != decision.OK {
		return d
	}
	h.Status = "resolved"
	return decision.OK
}
