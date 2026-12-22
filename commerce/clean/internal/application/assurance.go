package application

import "network/internal/domain"

type AssuranceCommand struct {
	Command
	Key string
}

type Traceability interface {
	Trace(lot string) (map[string]domain.Exposure, domain.Fault)
}

type ContainmentStock interface {
	Reserve(id, site, sku string, units int) domain.Fault
	Dispatch(id string) domain.Fault
	Cancel(id string) domain.Fault
}

type Outreach interface {
	Bulletin(id string) (sku, site, status string, end int, fault domain.Fault)
	Device(id string) (order, owner, status string, fault domain.Fault)
	Progress(sale string) (offer, status string, fault domain.Fault)
	OfferSKU(offer string) (string, domain.Fault)
	Repair(ticket string) (domain.RepairEvidence, domain.Fault)
}

type ReliefPayments interface {
	Payout(id, actor string, amount int) domain.Fault
	Payment(id string) (kind, status, originator string, amount, posted int, fault domain.Fault)
}

type AssuranceProviders interface {
	Traceability
	ContainmentStock
	Outreach
	ReliefPayments
}

type Assurance struct {
	Today     int
	Incidents map[string]*domain.Incident
	Alerts    map[string]*domain.Alert
	Holds     map[string]*domain.StockHold
	Notices   map[string]*domain.Notice
	Grants    map[string]*domain.Grant
	Audits    map[string]*domain.IncidentAudit
}

func NewAssurance() *Assurance {
	return &Assurance{
		Today:     1,
		Incidents: make(map[string]*domain.Incident),
		Alerts:    make(map[string]*domain.Alert),
		Holds:     make(map[string]*domain.StockHold),
		Notices:   make(map[string]*domain.Notice),
		Grants:    make(map[string]*domain.Grant),
		Audits:    make(map[string]*domain.IncidentAudit),
	}
}

func (a *Assurance) Handle(c AssuranceCommand, peers AssuranceProviders) Result {
	switch c.Op {
	case "advance":
		if c.Day <= a.Today || c.Day > domain.LastAssuranceDay {
			return outcome("stale")
		}
		a.Today = c.Day
		return Result{}
	case "incident":
		return outcome(a.openIncident(c.Command, peers))
	case "authorize", "dismiss", "close":
		i := a.Incidents[c.ID]
		if i == nil {
			return outcome(missing)
		}
		if c.Op == "close" {
			return outcome(i.Close(c.Actor, a.capture(c.ID, i)))
		}
		return outcome(i.Review(c.Actor, c.Op == "dismiss", c.Amount, c.Day, a.Today))
	case "hold", "isolate", "grade", "dispose":
		return outcome(a.contain(c.Command, peers))
	case "alert":
		return outcome(a.alert(c, peers))
	case "notice":
		return outcome(a.proposeNotice(c, peers))
	case "screen", "identify", "acknowledge", "verify", "escalate":
		return outcome(a.followUp(c.Command, peers))
	case "relief", "approve", "issue", "settle":
		return outcome(a.relief(c.Command, peers))
	case "audit":
		return outcome(a.audit(c.ID, c.Ref))
	default:
		return a.assuranceView(c.Command)
	}
}

func (a *Assurance) openIncident(c Command, p Traceability) domain.Fault {
	if a.Incidents[c.ID] != nil {
		return duplicate
	}
	i, f := domain.NewIncident(c.Ref, c.SKU, c.Kind, c.Actor, a.Today)
	if f != "" {
		return f
	}
	for _, other := range a.Incidents {
		if other.Lot == c.Ref && other.SKU == c.SKU {
			return duplicate
		}
	}
	trace, f := p.Trace(c.Ref)
	if f != "" {
		return f
	}
	if f := i.Capture(trace); f != "" {
		return f
	}
	a.Incidents[c.ID] = i
	return ""
}

func (a *Assurance) contain(c Command, p ContainmentStock) domain.Fault {
	h := a.Holds[c.ID]
	if c.Op == "hold" {
		if h != nil {
			return duplicate
		}
		i := a.Incidents[c.Ref]
		if i == nil {
			return missing
		}
		hold, f := i.RequestHold(c.Ref, c.Site, c.Units, a.capture(c.Ref, i).Compliance.Free)
		if f == "" {
			a.Holds[c.ID] = hold
		}
		return f
	}
	if h == nil {
		return missing
	}
	i := a.Incidents[h.Incident]
	switch c.Op {
	case "isolate":
		if h.Status == "held" {
			return ""
		}
		if h.Status != "requested" {
			return domain.Conflict
		}
		if f := p.Reserve(c.ID, h.Site, i.SKU, h.Units); f != "" && f != duplicate {
			return f
		}
		h.Status = "held"
	case "grade":
		return h.Grade(*i, c.Actor, c.Kind)
	case "dispose":
		if h.Status == "resolved" {
			return ""
		}
		if h.Status != "graded" {
			return domain.Conflict
		}
		dispose := p.Dispatch
		if h.Decision == "release" {
			dispose = p.Cancel
		}
		// Only this hold can terminate its reservation, and the decision is sealed.
		if f := dispose(c.ID); f != "" && f != domain.Conflict {
			return f
		}
		h.Status = "resolved"
	}
	return ""
}
