// Package disclosure coordinates a vault's evidence, review and retention cases.
package disclosure

import "network/group/records/internal/disclosure/model"

type Archive struct {
	Today     int
	Vaults    map[string]*model.Vault
	Documents map[string]*model.Document
	Holds     map[string]*model.Hold
	Requests  map[string]*model.Request
	Tickets   map[string]*model.Ticket
}

func NewArchive() *Archive {
	return &Archive{
		Today:     1,
		Vaults:    map[string]*model.Vault{},
		Documents: map[string]*model.Document{},
		Holds:     map[string]*model.Hold{},
		Requests:  map[string]*model.Request{},
		Tickets:   map[string]*model.Ticket{},
	}
}

type Filing struct {
	Sender, Status   string
	Period, Protocol int
}

type Peers interface {
	UnitStatus(unit string) (status, failure string)
	Filing(id string) (Filing, string)
	Payload(id string) (payload, failure string)
	Sign(id, mandate, actor, unit string, views int) string
}

type Service struct {
	*Archive
	Peers Peers
}

func (a *Archive) Advance(day int) string {
	if day <= a.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	a.Today = day
	return ""
}

func (s Service) Collection(id, unit, actor string, retention int) string {
	if s.Vaults[id] != nil {
		return "duplicate"
	}
	if retention < 1 || retention > 3650 {
		return "invalid"
	}
	status, err := s.Peers.UnitStatus(unit)
	if err != "" {
		return err
	}
	if status != "active" {
		return "conflict"
	}
	s.Vaults[id] = &model.Vault{Unit: unit, Custodian: actor, Status: "open", Retention: retention}
	return ""
}

func (s Service) Capture(id, vault, filing string) string {
	if s.Documents[id] != nil {
		return "duplicate"
	}
	v := s.Vaults[vault]
	if v == nil {
		return "missing"
	}
	if v.Status != "open" {
		return "conflict"
	}
	for _, d := range s.Documents {
		if d.Filing == filing {
			return "duplicate"
		}
	}
	source, err := s.Peers.Filing(filing)
	if err != "" {
		return err
	}
	if source.Status != "accepted" && source.Status != "superseded" {
		return "waiting"
	}
	s.Documents[id] = &model.Document{Vault: vault, Filing: filing, Sender: source.Sender, Period: source.Period, Protocol: source.Protocol, Status: "indexed"}
	return ""
}

func (s Service) Fetch(id string) string {
	d := s.Documents[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "indexed" {
		return "conflict"
	}
	payload, err := s.Peers.Payload(d.Filing)
	if err != "" {
		return err
	}
	return d.Store(payload, s.Today, s.Vaults[d.Vault].Retention)
}

func (a *Archive) Hold(id, doc, actor string) string {
	if a.Holds[id] != nil {
		return "duplicate"
	}
	d := a.Documents[doc]
	if d == nil {
		return "missing"
	}
	if d.Status != "stored" {
		return "conflict"
	}
	if a.Vaults[d.Vault].Custodian == actor {
		return "separation"
	}
	a.Holds[id] = &model.Hold{Document: doc, Holder: actor, Status: "active"}
	return ""
}

func (a *Archive) ActiveHolds(id string) int {
	n := 0
	for _, h := range a.Holds {
		if h.Document == id && h.Status == "active" {
			n++
		}
	}
	return n
}

func (a *Archive) Nominate(id, actor string) string {
	d := a.Documents[id]
	if d == nil {
		return "missing"
	}
	pending := false
	for _, r := range a.Requests {
		if r.Document == id && r.Outstanding() {
			pending = true
			break
		}
	}
	return d.Nominate(actor, a.Vaults[d.Vault].Custodian, a.Today, a.ActiveHolds(id), pending)
}

func (a *Archive) Inventory(id string) (stored, erased int) {
	for _, d := range a.Documents {
		if d.Vault != id {
			continue
		}
		if d.Payload != "" {
			stored++
		}
		if d.Status == "erased" {
			erased++
		}
	}
	return
}

func (s Service) Secure(id, op string) string {
	v := s.Vaults[id]
	if v == nil {
		return "missing"
	}
	switch op {
	case "lock":
		return v.Lock()
	case "unlock":
		return v.Unlock()
	}
	return "unknown"
}
func (s Service) Release(id, actor string) string {
	h := s.Holds[id]
	if h == nil {
		return "missing"
	}
	return h.Release(actor)
}
func (s Service) Retain(id, op, actor string, day int) string {
	d := s.Documents[id]
	if d == nil {
		return "missing"
	}
	switch op {
	case "extend":
		return d.Extend(day)
	case "erase":
		return d.Erase(actor, s.Vaults[d.Vault].Custodian)
	case "rescue":
		return d.Rescue(actor, s.Vaults[d.Vault].Custodian)
	}
	return "unknown"
}
