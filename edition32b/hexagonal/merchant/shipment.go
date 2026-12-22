package merchant

import "network/application"

type Shipment struct {
	Ref, Actor, Status string
}

func (m *Register) Label(id, ref, actor string) application.Status {
	if m.Shipments[id] != nil {
		return application.Duplicate
	}
	r := m.Returns[ref]
	if r == nil {
		return application.Missing
	}
	if r.Status != "authorized" {
		return application.Conflict
	}
	if _, exists := m.Labels[ref]; exists {
		return application.Duplicate
	}
	m.Shipments[id] = &Shipment{Ref: ref, Actor: actor, Status: "planned"}
	m.Labels[ref] = id
	return application.OK
}

func (m *Register) Tender(id string, carrier Carrier) application.Status {
	s := m.Shipments[id]
	if s == nil {
		return application.Missing
	}
	if s.Status != "planned" {
		return application.OK
	}
	r := m.Returns[s.Ref]
	if status := carrier.Book(id, s.Ref, r.Site, r.Units); status != application.OK {
		return status
	}
	s.Status = "moving"
	return application.OK
}

func (m *Register) Track(id string, carrier Carrier) application.Status {
	s := m.Shipments[id]
	if s == nil {
		return application.Missing
	}
	switch s.Status {
	case "planned":
		return application.Conflict
	case "delivered":
		return application.OK
	}
	if status := carrier.Track(id); status != application.OK {
		return status
	}
	s.Status = "delivered"
	return application.OK
}
