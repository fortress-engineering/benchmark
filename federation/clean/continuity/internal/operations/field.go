// Package operations coordinates field work against a single network snapshot.
package operations

import "network/group/continuity/internal/field"

type Asset struct {
	Unit   string
	Active bool
}

type Directory interface {
	Asset(id string) (Asset, string)
	Credential(id string) (field.Credential, string)
}

type Service struct {
	*field.Network
	Directory Directory
}

func (s Service) Commission(id, asset, custodian string, rate int64, kind string) string {
	f := field.Facility{Asset: asset, Custodian: custodian, Rate: rate, Kind: kind}
	if code := s.CheckSite(id, f); code != "" {
		return code
	}
	registration, code := s.Directory.Asset(asset)
	if code != "" {
		return code
	}
	f.Unit = registration.Unit
	return s.Network.Commission(id, f, registration.Active)
}

func (s Service) Dispatch(id, worker, key string) string {
	incident := s.Incidents[id]
	if incident == nil {
		return "missing"
	}
	if incident.Status != "assessed" {
		return "conflict"
	}
	cert, code := s.Directory.Credential(key)
	if code != "" {
		return code
	}
	return s.Assign(incident, worker, cert)
}

func (s Service) Triage(id, actor string, target int64) string {
	e := s.Incidents[id]
	if e == nil {
		return "missing"
	}
	return e.Triage(s.Facilities[e.Facility].Custodian, actor, target)
}

func (s Service) Recall(id, actor string) string {
	e := s.Incidents[id]
	if e == nil {
		return "missing"
	}
	return e.Recall(s.Facilities[e.Facility].Custodian, actor)
}

func (s Service) Begin(id, worker string) string {
	e := s.Incidents[id]
	if e == nil {
		return "missing"
	}
	return e.Begin(worker)
}

func (s Service) Restore(id, worker string, cost int64) string {
	e := s.Incidents[id]
	if e == nil {
		return "missing"
	}
	return e.Restore(worker, cost)
}

func (s Service) Verify(id, actor, decision string) string {
	e := s.Incidents[id]
	if e == nil {
		return "missing"
	}
	return e.Verify(s.Facilities[e.Facility].Custodian, actor, decision, s.Now)
}
