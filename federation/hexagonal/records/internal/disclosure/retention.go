package disclosure

type Hold struct {
	Document, Holder, Status string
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
	a.Holds[id] = &Hold{Document: doc, Holder: actor, Status: "active"}
	return ""
}

func (a *Archive) Release(id, actor string) string {
	h := a.Holds[id]
	if h == nil {
		return "missing"
	}
	if h.Status != "active" {
		return "conflict"
	}
	if actor != h.Holder {
		return "denied"
	}
	h.Status = "released"
	return ""
}

func (a *Archive) HoldCount(doc string) int {
	count := 0
	for _, h := range a.Holds {
		if h.Document == doc && h.Status == "active" {
			count++
		}
	}
	return count
}

func (a *Archive) Extend(id string, day int) string {
	d := a.Documents[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "stored" {
		return "conflict"
	}
	if day < 1 || day > 365000 {
		return "invalid"
	}
	if day <= d.Until {
		return "stale"
	}
	d.Until = day
	return ""
}

func (a *Archive) Nominate(id, actor string) string {
	d := a.Documents[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "stored" {
		return "conflict"
	}
	if a.Vaults[d.Vault].Custodian != actor {
		return "denied"
	}
	if a.Today <= d.Until {
		return "early"
	}
	if a.HoldCount(id) > 0 {
		return "held"
	}
	for _, request := range a.Requests {
		if request.Document == id && request.outstanding() {
			return "pending"
		}
	}
	d.Status = "retiring"
	return ""
}

func (a *Archive) retiring(id, actor string) (*Document, string) {
	d := a.Documents[id]
	if d == nil {
		return nil, "missing"
	}
	if d.Status != "retiring" {
		return nil, "conflict"
	}
	if actor == a.Vaults[d.Vault].Custodian {
		return nil, "separation"
	}
	return d, ""
}

func (a *Archive) Rescue(id, actor string) string {
	d, failure := a.retiring(id, actor)
	if failure != "" {
		return failure
	}
	d.Status = "stored"
	return ""
}

func (a *Archive) Erase(id, actor string) string {
	d, failure := a.retiring(id, actor)
	if failure != "" {
		return failure
	}
	d.Payload = ""
	d.Status = "erased"
	return ""
}
