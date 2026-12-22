// Package disclosure owns the local copy of a filing and its review history.
package disclosure

type Charter interface {
	Unit(id string) (company, status, failure string)
	SignAudit(id, mandate, actor, unit string, views int) string
}

type Filings interface {
	Lookup(id string) (Metadata, string)
	Payload(id string) (payload, failure string)
}

type Metadata struct {
	Sender, Status   string
	Period, Protocol int
}

type Vault struct {
	Unit, Custodian, Status string
	Retention               int
}

type Document struct {
	Vault, Filing, Sender, Status string
	Period, Protocol, Until       int
	Payload                       string
}

type Archive struct {
	Today     int
	Vaults    map[string]*Vault
	Documents map[string]*Document
	Holds     map[string]*Hold
	Requests  map[string]*Request
	Tickets   map[string]*Ticket
}

func New() Archive {
	return Archive{
		Today:  1,
		Vaults: map[string]*Vault{}, Documents: map[string]*Document{},
		Holds: map[string]*Hold{}, Requests: map[string]*Request{}, Tickets: map[string]*Ticket{},
	}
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

func (a *Archive) Collection(id, unit, custodian string, retention int, charter Charter) string {
	if a.Vaults[id] != nil {
		return "duplicate"
	}
	if retention < 1 || retention > 3650 {
		return "invalid"
	}
	_, status, failure := charter.Unit(unit)
	if failure != "" {
		return failure
	}
	if status != "active" {
		return "conflict"
	}
	a.Vaults[id] = &Vault{Unit: unit, Custodian: custodian, Retention: retention, Status: "open"}
	return ""
}

func (a *Archive) Lock(id string) string {
	v := a.Vaults[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "open" {
		return "conflict"
	}
	v.Status = "locked"
	return ""
}

func (a *Archive) Unlock(id string) string {
	v := a.Vaults[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "locked" {
		return "conflict"
	}
	v.Status = "open"
	return ""
}

func (a *Archive) Capture(id, vault, filing string, filings Filings) string {
	if a.Documents[id] != nil {
		return "duplicate"
	}
	v := a.Vaults[vault]
	if v == nil {
		return "missing"
	}
	if v.Status != "open" {
		return "conflict"
	}
	for _, doc := range a.Documents {
		if doc.Filing == filing {
			return "duplicate"
		}
	}
	meta, failure := filings.Lookup(filing)
	if failure != "" {
		return failure
	}
	if meta.Status != "accepted" && meta.Status != "superseded" {
		return "waiting"
	}
	a.Documents[id] = &Document{
		Vault: vault, Filing: filing, Sender: meta.Sender,
		Period: meta.Period, Protocol: meta.Protocol, Status: "indexed",
	}
	return ""
}

func (a *Archive) Fetch(id string, filings Filings) string {
	d := a.Documents[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "indexed" {
		return "conflict"
	}
	payload, failure := filings.Payload(d.Filing)
	if failure != "" {
		return failure
	}
	if !d.matches(payload) {
		return "corrupt"
	}
	d.Payload = payload
	d.Until = a.Today + a.Vaults[d.Vault].Retention
	d.Status = "stored"
	return ""
}

func (a *Archive) Inventory(id string) (vault *Vault, stored, erased int) {
	vault = a.Vaults[id]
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
