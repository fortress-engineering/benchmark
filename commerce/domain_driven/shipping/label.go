// Package shipping owns the single delivery route for each labeled return.
package shipping

import "network/decision"

type Parcel struct {
	Return, Site string
	Units        int
}
type Label struct {
	Parcel
	Actor, Status string
}
type Carrier interface {
	Book(id string, parcel Parcel) decision.Code
	Track(id string) decision.Code
}
type Register struct {
	Labels   map[string]*Label
	ByReturn map[string]string
}

func New() Register {
	return Register{Labels: make(map[string]*Label), ByReturn: make(map[string]string)}
}

func (r Register) Plan(id, actor string, parcel Parcel) decision.Code {
	if r.Labels[id] != nil || r.ByReturn[parcel.Return] != "" {
		return decision.Duplicate
	}
	r.Labels[id] = &Label{Parcel: parcel, Actor: actor, Status: "planned"}
	r.ByReturn[parcel.Return] = id
	return decision.OK
}

func (r Register) AwaitingDelivery(ref string) bool {
	id, ok := r.ByReturn[ref]
	return ok && r.Labels[id].Status != "delivered"
}

func (l *Label) Tender(id string, carrier Carrier) decision.Code {
	if l == nil {
		return decision.Missing
	}
	if l.Status != "planned" {
		return decision.OK
	}
	if d := carrier.Book(id, l.Parcel); d != decision.OK {
		return d
	}
	l.Status = "moving"
	return decision.OK
}

func (l *Label) Track(id string, carrier Carrier) decision.Code {
	if l == nil {
		return decision.Missing
	}
	if l.Status == "planned" {
		return decision.Conflict
	}
	if l.Status == "delivered" {
		return decision.OK
	}
	if d := carrier.Track(id); d != decision.OK {
		return d
	}
	l.Status = "delivered"
	return decision.OK
}
