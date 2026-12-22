package field

type Incident struct {
	Facility, Kind, Reporter, Status, Worker string
	Opened, Target, Cost, Closed             int64
}

func (n *Network) hasOpenIncident(origin string) bool {
	for _, e := range n.Incidents {
		if e.Facility == origin && e.Status != "closed" {
			return true
		}
	}
	return false
}

func (n *Network) Report(id, origin, kind, reporter string) string {
	if n.Incidents[id] != nil {
		return "duplicate"
	}
	if code := n.Operating(origin); code != "" {
		return code
	}
	if kind != "fire" && kind != "outage" {
		return "invalid"
	}
	if n.hasOpenIncident(origin) {
		return "busy"
	}
	n.Incidents[id] = &Incident{Facility: origin, Kind: kind, Reporter: reporter, Status: "reported", Opened: n.Now}
	return ""
}

func (e *Incident) Triage(custodian, actor string, target int64) string {
	if e.Status != "reported" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	if target < 1 || target > 720 {
		return "invalid"
	}
	e.Target, e.Status = target, "assessed"
	return ""
}

type Credential struct {
	Worker, Activity string
	ThroughDay       int64
	Current          bool
}

func (n *Network) Assign(e *Incident, worker string, cert Credential) string {
	if cert.Worker != worker || cert.Activity != n.Facilities[e.Facility].Kind {
		return "mismatch"
	}
	if !cert.Current {
		return "conflict"
	}
	if cert.ThroughDay < 1+(n.Now-1)/24 {
		return "expired"
	}
	for _, other := range n.Incidents {
		if other.Worker == worker && other.Status != "closed" {
			return "busy"
		}
	}
	e.Worker, e.Status = worker, "assigned"
	return ""
}

func (e *Incident) Recall(custodian, actor string) string {
	if e.Status != "assigned" && e.Status != "repairing" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	e.Worker, e.Status = "", "assessed"
	return ""
}

func (e *Incident) Begin(worker string) string {
	if e.Status != "assigned" {
		return "conflict"
	}
	if worker != e.Worker {
		return "denied"
	}
	e.Status = "repairing"
	return ""
}

func (e *Incident) Restore(worker string, cost int64) string {
	if e.Status != "repairing" {
		return "conflict"
	}
	if worker != e.Worker {
		return "denied"
	}
	if cost < 0 || cost > 1_000_000-e.Cost {
		return "invalid"
	}
	e.Cost += cost
	e.Status = "checking"
	return ""
}

func (e *Incident) Verify(custodian, actor, decision string, now int64) string {
	if e.Status != "checking" {
		return "conflict"
	}
	if actor == e.Reporter || actor == custodian {
		return "separation"
	}
	switch decision {
	case "pass":
		// The assignment ends at closure. Keep the worker for the event record.
		e.Status, e.Closed = "closed", now
	case "retry":
		e.Status = "repairing"
	default:
		return "invalid"
	}
	return ""
}

func (n *Network) Overdue() map[string]int64 {
	hours := map[string]int64{}
	for id, e := range n.Incidents {
		excess := n.Now - e.Opened - e.Target
		if e.Status != "closed" && e.Target != 0 && excess > 0 {
			hours[id] = excess
		}
	}
	return hours
}

type Finding struct {
	Asset, Unit                        string
	Opened, Closed, Excess, Cost, Loss int64
}

func (n *Network) Finding(id string) (Finding, string) {
	e := n.Incidents[id]
	if e == nil {
		return Finding{}, "missing"
	}
	if e.Status != "closed" {
		return Finding{}, "conflict"
	}
	f := n.Facilities[e.Facility]
	duration := e.Closed - e.Opened
	return Finding{Asset: f.Asset, Unit: f.Unit, Opened: e.Opened, Closed: e.Closed, Excess: max(0, duration-e.Target), Cost: e.Cost, Loss: duration * f.Rate}, ""
}
