package continuity

import (
	"strconv"
	"strings"

	"network/group/continuity/internal/field"
	"network/group/continuity/internal/operations"
	"network/wire"
)

// Outage processes one command against the field network.
func Outage(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return transact(previous, "outage", field.New, func(n *field.Network) (map[string]string, string) {
		return fieldCommand(operations.Service{Network: n, Directory: gateway{call}}, c)
	})
}

func fieldCommand(s operations.Service, c wire.Command) (map[string]string, string) {
	switch c.Op {
	case "advance":
		return nil, s.Advance(int64(c.Day))
	case "commission":
		return nil, s.Commission(c.ID, c.Ref, c.Actor, int64(c.Amount), c.Kind)
	case "suspend", "reopen":
		return nil, s.SetSuspended(c.ID, c.Op == "suspend")
	case "depend":
		return nil, s.Depend(c.ID, c.Ref)
	case "isolate":
		return nil, s.Isolate(c.ID, c.Ref)
	case "report":
		return nil, s.Report(c.ID, c.Ref, c.Kind, c.Actor)
	case "dispatch":
		return nil, s.Dispatch(c.ID, c.Ref, c.Key)
	case "triage":
		return nil, s.Triage(c.ID, c.Actor, int64(c.Units))
	case "recall":
		return nil, s.Recall(c.ID, c.Actor)
	case "begin":
		return nil, s.Begin(c.ID, c.Ref)
	case "restore":
		return nil, s.Restore(c.ID, c.Ref, int64(c.Amount))
	case "verify":
		return nil, s.Verify(c.ID, c.Actor, c.Kind)
	default:
		return fieldRead(s.Network, c)
	}
}

func fieldRead(n *field.Network, c wire.Command) (map[string]string, string) {
	switch c.Op {
	case "facility":
		f := n.Facilities[c.ID]
		if f == nil {
			return nil, "missing"
		}
		return row(c.ID, f.Asset, f.Unit, f.Custodian, f.Rate, f.Kind, f.Status, f.Downtime)
	case "impact":
		rows := map[string]string{}
		for id, events := range n.Impact() {
			rows[id] = strings.Join(events, ",")
		}
		return rows, ""
	case "critical":
		hops, code := n.Critical(c.ID)
		if code != "" {
			return nil, code
		}
		rows := map[string]string{}
		for id, distance := range hops {
			rows[id] = strconv.Itoa(distance)
		}
		return rows, ""
	case "ledger":
		l := n.Ledger()
		return row("loss", l.Now, l.Active, l.Affected, l.Loss)
	case "event":
		e := n.Incidents[c.ID]
		if e == nil {
			return nil, "missing"
		}
		return row(c.ID, e.Facility, e.Reporter, e.Opened, e.Status, e.Target, e.Worker, e.Cost, e.Closed)
	case "finding":
		f, code := n.Finding(c.ID)
		if code != "" {
			return nil, code
		}
		if c.Version == 1 {
			return row(c.ID, f.Asset, f.Unit, f.Opened, f.Closed, f.Excess, f.Cost)
		}
		return row(c.ID, f.Asset, f.Unit, f.Opened, f.Closed, f.Excess, f.Cost, f.Loss)
	case "overdue":
		rows := map[string]string{}
		for id, hours := range n.Overdue() {
			rows[id] = strconv.FormatInt(hours, 10)
		}
		return rows, ""
	default:
		return nil, "unknown"
	}
}
