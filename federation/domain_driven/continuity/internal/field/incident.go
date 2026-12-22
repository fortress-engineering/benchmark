package field

type incident struct {
	Origin, Reporter, Kind, Status string
	Opened, Target                 int
	Worker                         string
	Cost                           int64
	Closed                         int
}

type credential struct {
	Worker, Activity string
	Current          bool
	Through          int
}

type credentialLookup func(string) (credential, string)

type registeredAsset struct {
	Unit   string
	Active bool
}

type assetLookup func(string) (registeredAsset, string)

func (n *network) hasDirectIncident(origin string) bool {
	for _, event := range n.Incidents {
		if event.Origin == origin && event.Status != "closed" {
			return true
		}
	}
	return false
}

func (n *network) report(id, origin, kind, reporter string) string {
	if n.Incidents[id] != nil {
		return "duplicate"
	}
	if code := n.operating(origin); code != "ok" {
		return code
	}
	if kind != "outage" && kind != "fire" {
		return "invalid"
	}
	if n.hasDirectIncident(origin) {
		return "busy"
	}
	n.Incidents[id] = &incident{Origin: origin, Reporter: reporter, Kind: kind, Opened: n.Now, Status: "reported"}
	return "ok"
}

func (e *incident) triage(actor, custodian string, target int) string {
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
	return "ok"
}

func (n *network) dispatch(e *incident, worker, certificate string, read credentialLookup) string {
	if e.Status != "assessed" {
		return "conflict"
	}
	cert, code := read(certificate)
	if code != "ok" {
		return code
	}
	if cert.Worker != worker || cert.Activity != n.Facilities[e.Origin].Kind {
		return "mismatch"
	}
	if !cert.Current {
		return "conflict"
	}
	if cert.Through < (n.Now-1)/24+1 {
		return "expired"
	}
	for _, other := range n.Incidents {
		if other.Worker == worker && other.Status != "closed" {
			return "busy"
		}
	}
	e.Worker, e.Status = worker, "assigned"
	return "ok"
}

func (e *incident) recall(actor, custodian string) string {
	if e.Status != "assigned" && e.Status != "repairing" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	e.Worker, e.Status = "", "assessed"
	return "ok"
}

func (e *incident) begin(worker string) string {
	if e.Status != "assigned" {
		return "conflict"
	}
	if worker != e.Worker {
		return "denied"
	}
	e.Status = "repairing"
	return "ok"
}

func (e *incident) restore(worker string, cost int64) string {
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
	return "ok"
}

func (e *incident) verify(actor, custodian, outcome string, now int) string {
	if e.Status != "checking" {
		return "conflict"
	}
	if actor == e.Reporter || actor == custodian {
		return "separation"
	}
	switch outcome {
	case "retry":
		e.Status = "repairing"
	case "pass":
		// Closure releases the assignment while retaining who did the work.
		e.Status, e.Closed = "closed", now
	default:
		return "invalid"
	}
	return "ok"
}

func (e *incident) excess(at int) int {
	return max(0, at-e.Opened-e.Target)
}
