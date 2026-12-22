package assurance

import "network/application"

type Hold struct {
	Incident, Site, Status, Decision, Inspector string
	Units                                       int
}

func (o *Office) Hold(id, ref, site string, units int) application.Status {
	if o.Holds[id] != nil {
		return application.Duplicate
	}
	i := o.Incidents[ref]
	if s := i.active(); s != application.OK {
		return s
	}
	if i.Severity == "advisory" {
		return "excluded"
	}
	if units < 1 || units > 10000 {
		return application.Invalid
	}
	if units > o.Compliance(ref).Free {
		return "excess"
	}
	o.Holds[id] = &Hold{Incident: ref, Site: site, Units: units, Status: "requested"}
	return application.OK
}

func (o *Office) Isolate(id string, stock Reservations) application.Status {
	h := o.Holds[id]
	if h == nil {
		return application.Missing
	}
	if h.Status == "held" {
		return application.OK
	}
	if h.Status != "requested" {
		return application.Conflict
	}
	if s := stock.Reserve(id, h.Site, o.Incidents[h.Incident].SKU, h.Units); s != application.OK {
		return s
	}
	h.Status = "held"
	return application.OK
}

func (o *Office) Grade(id, inspector, decision string) application.Status {
	h := o.Holds[id]
	if h == nil {
		return application.Missing
	}
	if h.Status != "held" {
		return application.Conflict
	}
	i := o.Incidents[h.Incident]
	if !i.independent(inspector) {
		return application.Forbidden
	}
	if decision != "destroy" && (decision != "release" || i.Severity == "critical") {
		return application.Invalid
	}
	h.Status, h.Decision, h.Inspector = "graded", decision, inspector
	return application.OK
}

func (o *Office) Dispose(id string, stock Reservations) application.Status {
	h := o.Holds[id]
	if h == nil {
		return application.Missing
	}
	if h.Status == "resolved" {
		return application.OK
	}
	if h.Status != "graded" {
		return application.Conflict
	}
	action := stock.Dispatch
	if h.Decision == "release" {
		action = stock.Cancel
	}
	if s := action(id); s != application.OK {
		return s
	}
	h.Status = "resolved"
	return application.OK
}
