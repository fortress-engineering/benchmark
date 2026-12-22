// Package count owns blind counts, reviews and approved posting intents.
package count

import "network/application"

type Office struct {
	Today  int
	Rules  map[string]Policy
	Lines  map[string]*Line
	Sheets map[string]*Sheet
	Bins   map[string]*Bin
	Audits map[string]Audit
}

func New() *Office {
	return &Office{Today: 1, Rules: make(map[string]Policy), Lines: make(map[string]*Line),
		Sheets: make(map[string]*Sheet), Bins: make(map[string]*Bin), Audits: make(map[string]Audit)}
}

type Policy struct {
	SKU                                     string
	Tolerance, Value, Interval, BasisPoints int
}

type Line struct {
	Site, Policy, Open string
	Due                int
	Classification
}

func (o *Office) Advance(day int) application.Status {
	if day <= o.Today || day > 365000 {
		return "stale"
	}
	o.Today = day
	return application.OK
}

func (o *Office) Policy(id string, p Policy) application.Status {
	if _, exists := o.Rules[id]; exists {
		return application.Duplicate
	}
	if p.Tolerance < 0 || p.Tolerance > 10000 || p.Value < 1 || p.Value > 100000 ||
		p.Interval < 1 || p.Interval > 365 || p.BasisPoints < 0 || p.BasisPoints > 10000 {
		return application.Invalid
	}
	o.Rules[id] = p
	return application.OK
}

func (o *Office) Register(id, policy, site string) application.Status {
	if o.Lines[id] != nil {
		return application.Duplicate
	}
	p, ok := o.Rules[policy]
	if !ok {
		return application.Missing
	}
	for _, l := range o.Lines {
		if l.Site == site && o.Rules[l.Policy].SKU == p.SKU {
			return application.Duplicate
		}
	}
	o.Lines[id] = &Line{Site: site, Policy: policy, Due: o.Today}
	return application.OK
}

type Inspection struct {
	SKU                 string
	Due, Late, Priority int
}

func (o *Office) Due(site string) map[string]Inspection {
	due := make(map[string]Inspection)
	for id, l := range o.Lines {
		if l.Site != site || l.Open != "" || l.Due > o.Today {
			continue
		}
		p := o.Rules[l.Policy]
		late := o.Today - l.Due
		due[id] = Inspection{p.SKU, l.Due, late, (late + 1) * p.Value}
	}
	return due
}

type Sheet struct {
	Line, Planner, Status    string
	Opened, Before, Reserved int
	Bins                     []string
	Variance
	Cause, Analyst, Supervisor string
	Posted                     int
}

func (o *Office) Open(id, line, planner string, source StockReader) application.Status {
	if o.Sheets[id] != nil {
		return application.Duplicate
	}
	l := o.Lines[line]
	if l == nil {
		return application.Missing
	}
	if l.Open != "" {
		return "busy"
	}
	stock, status := source.Stock(l.Site, o.Rules[l.Policy].SKU)
	if status != application.OK {
		return status
	}
	if !stock.Open {
		return "frozen"
	}
	o.Sheets[id] = &Sheet{Line: line, Planner: planner, Status: "counting", Opened: o.Today, Before: stock.Saleable, Reserved: stock.Reserved}
	l.Open = id
	return application.OK
}
