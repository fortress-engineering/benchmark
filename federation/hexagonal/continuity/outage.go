package continuity

import (
	"network/group/continuity/internal/field"
	"network/wire"
	"sort"
	"strconv"
	"strings"
)

// Outage handles one field command against an isolated network snapshot.
func Outage(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return snapshot("outage/1", previous, field.New, func(n *field.Network) (map[string]string, string) {
		return outageCommand(n, c, peer(call))
	})
}

func outageCommand(n *field.Network, c wire.Command, p peer) (map[string]string, string) {
	switch c.Op {
	case "advance":
		return nil, n.Advance(int64(c.Day))
	case "commission":
		return nil, n.Commission(c.ID, c.Ref, c.Actor, int64(c.Amount), c.Kind, p)
	case "suspend", "reopen":
		return nil, n.ChangeService(c.ID, c.Op == "suspend")
	case "depend":
		return nil, n.Depend(c.ID, c.Ref)
	case "isolate":
		return nil, n.Isolate(c.ID, c.Ref)
	case "report":
		return nil, n.Report(c.ID, c.Ref, c.Kind, c.Actor)
	case "triage":
		return nil, n.Triage(c.ID, c.Actor, int64(c.Units))
	case "dispatch":
		return nil, n.Dispatch(c.ID, c.Ref, c.Key, p)
	case "recall":
		return nil, n.Recall(c.ID, c.Actor)
	case "begin":
		return nil, n.Begin(c.ID, c.Ref)
	case "restore":
		return nil, n.Restore(c.ID, c.Ref, int64(c.Amount))
	case "verify":
		return nil, n.Verify(c.ID, c.Actor, c.Kind)
	case "facility":
		f := n.Facilities[c.ID]
		if f == nil {
			return nil, "missing"
		}
		return row(c.ID, "%s:%s:%s:%d:%s:%s:%d", f.Asset, f.Unit, f.Custodian, f.Rate, f.Kind, f.Status, f.Downtime)
	case "event":
		e := n.Events[c.ID]
		if e == nil {
			return nil, "missing"
		}
		return row(c.ID, "%s:%s:%d:%s:%d:%s:%d:%d", e.Facility, e.Reporter, e.Opened, e.Status, e.Target, optional(e.Worker), e.Cost, e.Closed)
	case "finding":
		f, code := n.Finding(c.ID)
		if code != "" {
			return nil, code
		}
		if c.Version == 1 {
			return row(c.ID, "%s:%s:%d:%d:%d:%d", f.Asset, f.Unit, f.Opened, f.Closed, f.Excess, f.Cost)
		}
		return row(c.ID, "%s:%s:%d:%d:%d:%d:%d", f.Asset, f.Unit, f.Opened, f.Closed, f.Excess, f.Cost, f.Loss)
	case "ledger":
		active, affected, loss := n.Ledger()
		return row("loss", "%d:%d:%d:%d", n.Now, active, affected, loss)
	case "impact":
		rows := map[string]string{}
		for location, events := range n.Impact() {
			sort.Strings(events)
			rows[location] = strings.Join(events, ",")
		}
		return rows, ""
	case "critical":
		levels, code := n.Critical(c.ID)
		if code != "" {
			return nil, code
		}
		rows := map[string]string{}
		for id, distance := range levels {
			rows[id] = strconv.Itoa(distance)
		}
		return rows, ""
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
