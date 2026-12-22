package disclosure

// The vault governs intake, while custody obligations on existing records
// continue during a lock.
type vault struct {
	Unit, Custodian, Status string
	Retention               int
	Documents               map[string]*document
}

func (v *vault) lock() string {
	if v.Status != "open" {
		return "conflict"
	}
	v.Status = "locked"
	return ""
}

func (v *vault) unlock() string {
	if v.Status != "locked" {
		return "conflict"
	}
	v.Status = "open"
	return ""
}

type filingIndex struct {
	Sender, Status   string
	Period, Protocol int
}

func (v *vault) capture(id, key string, exists bool, index func() (filingIndex, string)) string {
	if v.Status != "open" {
		return "conflict"
	}
	if exists {
		return "duplicate"
	}
	entry, err := index()
	if err != "" {
		return err
	}
	if entry.Status != "accepted" && entry.Status != "superseded" {
		return "waiting"
	}
	v.Documents[id] = &document{Filing: key, Sender: entry.Sender, Period: entry.Period,
		Protocol: entry.Protocol, Status: "indexed", Holds: make(map[string]*hold), Requests: make(map[string]*request)}
	return ""
}

func (v *vault) requestAccess(id, docID, recipient, kind string, expiry, views, today int) string {
	d := v.Documents[docID]
	if d.Status != "stored" || v.Status != "open" {
		return "conflict"
	}
	if recipient == v.Custodian {
		return "separation"
	}
	if kind != "full" && kind != "summary" {
		return "invalid"
	}
	if expiry < today || expiry > 365000 || expiry > d.Until || views < 1 || views > 10 {
		return "invalid"
	}
	d.Requests[id] = &request{Recipient: recipient, Kind: kind, Expiry: expiry, Views: views, Status: "requested", Tickets: make(map[string]int)}
	return ""
}
