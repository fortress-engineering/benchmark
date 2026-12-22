package disclosure

type document struct {
	Filing, Sender, Status  string
	Period, Protocol, Until int
	Payload                 string `json:",omitempty"`
	Holds                   map[string]*hold
	Requests                map[string]*request
}

type hold struct{ Holder, Status string }

func (d *document) fetch(today, retention int, fetch func() (string, string)) string {
	if d.Status != "indexed" {
		return "conflict"
	}
	payload, err := fetch()
	if err != "" {
		return err
	}
	if !d.matches(payload) {
		return "corrupt"
	}
	d.Payload = payload
	d.Until = today + retention
	d.Status = "stored"
	return ""
}

func (d *document) placeHold(id, actor, custodian string) string {
	if d.Status != "stored" {
		return "conflict"
	}
	if actor == custodian {
		return "separation"
	}
	d.Holds[id] = &hold{Holder: actor, Status: "active"}
	return ""
}

func (h *hold) release(actor string) string {
	if h.Status != "active" {
		return "conflict"
	}
	if h.Holder != actor {
		return "denied"
	}
	h.Status = "released"
	return ""
}

func (d *document) activeHolds() int {
	count := 0
	for _, h := range d.Holds {
		if h.Status == "active" {
			count++
		}
	}
	return count
}

func (d *document) extend(day int) string {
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

// Time alone cannot discharge an outstanding review. Expiration must
// be recorded explicitly before the custodian may start disposal.
func (d *document) nominate(actor, custodian string, today int) string {
	if d.Status != "stored" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	if today <= d.Until {
		return "early"
	}
	if d.activeHolds() > 0 {
		return "held"
	}
	for _, r := range d.Requests {
		switch r.Status {
		case "requested", "reviewed", "active":
			return "pending"
		}
	}
	d.Status = "retiring"
	return ""
}

func (d *document) rescue(actor, custodian string) string {
	if d.Status != "retiring" {
		return "conflict"
	}
	if actor == custodian {
		return "separation"
	}
	d.Status = "stored"
	return ""
}

func (d *document) erase(actor, custodian string) string {
	if d.Status != "retiring" {
		return "conflict"
	}
	if actor == custodian {
		return "separation"
	}
	d.Payload = ""
	d.Status = "erased"
	return ""
}
