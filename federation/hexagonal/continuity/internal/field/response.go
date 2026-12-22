package field

type Credential struct {
	Worker, Activity string
	Through          int64
	Current          bool
}

type Credentials interface {
	Credential(key string) (Credential, string)
}

type Incident struct {
	Facility, Kind, Reporter, Status, Worker string
	Opened, Target, Cost, Closed             int64
}

func (n *Network) directIncident(facility string) bool {
	for _, e := range n.Events {
		if e.Facility == facility && e.Status != "closed" {
			return true
		}
	}
	return false
}

func (n *Network) Report(id, facility, kind, reporter string) string {
	if n.Events[id] != nil {
		return "duplicate"
	}
	if code := n.operating(facility); code != "" {
		return code
	}
	if kind != "outage" && kind != "fire" {
		return "invalid"
	}
	if n.directIncident(facility) {
		return "busy"
	}
	n.Events[id] = &Incident{Facility: facility, Kind: kind, Reporter: reporter, Opened: n.Now, Status: "reported"}
	return ""
}

func (n *Network) Triage(id, custodian string, target int64) string {
	e := n.Events[id]
	if e == nil {
		return "missing"
	}
	if e.Status != "reported" {
		return "conflict"
	}
	if n.Facilities[e.Facility].Custodian != custodian {
		return "denied"
	}
	if target < 1 || target > 720 {
		return "invalid"
	}
	e.Target, e.Status = target, "assessed"
	return ""
}

func (n *Network) Dispatch(id, worker, key string, credentials Credentials) string {
	e := n.Events[id]
	if e == nil {
		return "missing"
	}
	if e.Status != "assessed" {
		return "conflict"
	}
	c, code := credentials.Credential(key)
	if code != "" {
		return code
	}
	if c.Worker != worker || c.Activity != n.Facilities[e.Facility].Kind {
		return "mismatch"
	}
	if !c.Current {
		return "conflict"
	}
	if c.Through < (n.Now-1)/24+1 {
		return "expired"
	}
	for _, other := range n.Events {
		if other.Worker == worker && (other.Status == "assigned" || other.Status == "repairing" || other.Status == "checking") {
			return "busy"
		}
	}
	e.Worker, e.Status = worker, "assigned"
	return ""
}

func (n *Network) Recall(id, custodian string) string {
	e := n.Events[id]
	if e == nil {
		return "missing"
	}
	if e.Status != "assigned" && e.Status != "repairing" {
		return "conflict"
	}
	if n.Facilities[e.Facility].Custodian != custodian {
		return "denied"
	}
	e.Worker, e.Status = "", "assessed"
	return ""
}

func (n *Network) Begin(id, worker string) string {
	e := n.Events[id]
	if e == nil {
		return "missing"
	}
	if e.Status != "assigned" {
		return "conflict"
	}
	if worker != e.Worker {
		return "denied"
	}
	e.Status = "repairing"
	return ""
}

func (n *Network) Restore(id, worker string, cost int64) string {
	e := n.Events[id]
	if e == nil {
		return "missing"
	}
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

func (n *Network) Verify(id, actor, verdict string) string {
	e := n.Events[id]
	if e == nil {
		return "missing"
	}
	if e.Status != "checking" {
		return "conflict"
	}
	if actor == e.Reporter || actor == n.Facilities[e.Facility].Custodian {
		return "separation"
	}
	switch verdict {
	case "retry":
		e.Status = "repairing"
	case "pass":
		e.Status, e.Closed = "closed", n.Now
	default:
		return "invalid"
	}
	return ""
}

func (n *Network) Overdue() map[string]int64 {
	rows := make(map[string]int64)
	for id, e := range n.Events {
		excess := n.Now - e.Opened - e.Target
		if e.Status != "closed" && e.Target > 0 && excess > 0 {
			rows[id] = excess
		}
	}
	return rows
}

type Finding struct {
	Asset, Unit                        string
	Opened, Closed, Excess, Cost, Loss int64
}

func (n *Network) Finding(id string) (Finding, string) {
	e := n.Events[id]
	if e == nil {
		return Finding{}, "missing"
	}
	if e.Status != "closed" {
		return Finding{}, "conflict"
	}
	f := n.Facilities[e.Facility]
	duration := e.Closed - e.Opened
	return Finding{f.Asset, f.Unit, e.Opened, e.Closed, max(0, duration-e.Target), e.Cost, duration * f.Rate}, ""
}
