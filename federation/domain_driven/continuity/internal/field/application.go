package field

import (
	"fmt"
	"network/group/continuity/internal/snapshot"
	"network/wire"
	"sort"
	"strconv"
	"strings"
)

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return snapshot.Run("outage/1", previous, newNetwork, func(n *network) wire.Result {
		return execute(n, c, directory{call})
	})
}

func result(code string) wire.Result {
	return wire.Result{Code: code}
}

func projection(rows map[string]string) wire.Result {
	return wire.Result{Code: "ok", Rows: rows}
}

func row(id, format string, values ...any) wire.Result {
	return projection(map[string]string{id: fmt.Sprintf(format, values...)})
}

func execute(n *network, c wire.Command, peers directory) wire.Result {
	switch c.Op {
	case "advance":
		return result(n.advance(c.Day))
	case "commission":
		return result(n.commission(c.ID, c.Ref, c.Actor, c.Kind, int64(c.Amount), peers.asset))
	case "suspend", "reopen":
		return result(n.changeService(c.ID, c.Op == "suspend"))
	case "depend":
		return result(n.depend(c.ID, c.Ref))
	case "isolate":
		return result(n.isolate(c.ID, c.Ref))
	case "facility":
		f := n.Facilities[c.ID]
		if f == nil {
			return result("missing")
		}
		return row(c.ID, "%s:%s:%s:%d:%s:%s:%d", f.Asset, f.Unit, f.Custodian, f.Rate, f.Kind, f.Status, f.Downtime)
	case "impact":
		rows := make(map[string]string)
		for id, causes := range n.impact() {
			sort.Strings(causes)
			rows[id] = strings.Join(causes, ",")
		}
		return projection(rows)
	case "critical":
		if code := n.operating(c.ID); code != "ok" {
			return result(code)
		}
		rows := make(map[string]string)
		for id, hops := range n.distances(c.ID) {
			if hops > 0 {
				rows[id] = strconv.Itoa(hops)
			}
		}
		return projection(rows)
	case "ledger":
		active, affected, loss := n.ledger()
		return row("loss", "%d:%d:%d:%d", n.Now, active, affected, loss)
	case "report":
		return result(n.report(c.ID, c.Ref, c.Kind, c.Actor))
	case "overdue":
		rows := make(map[string]string)
		for id, e := range n.Incidents {
			if e.Status != "closed" && e.Target > 0 && e.excess(n.Now) > 0 {
				rows[id] = strconv.Itoa(e.excess(n.Now))
			}
		}
		return projection(rows)
	case "triage", "dispatch", "recall", "begin", "restore", "verify", "event", "finding":
		e := n.Incidents[c.ID]
		if e == nil {
			return result("missing")
		}
		return incidentRequest(n, e, c, peers)
	default:
		return result("unknown")
	}
}

func incidentRequest(n *network, e *incident, c wire.Command, peers directory) wire.Result {
	origin := n.Facilities[e.Origin]
	switch c.Op {
	case "triage":
		return result(e.triage(c.Actor, origin.Custodian, c.Units))
	case "dispatch":
		return result(n.dispatch(e, c.Ref, c.Key, peers.credential))
	case "recall":
		return result(e.recall(c.Actor, origin.Custodian))
	case "begin":
		return result(e.begin(c.Ref))
	case "restore":
		return result(e.restore(c.Ref, int64(c.Amount)))
	case "verify":
		return result(e.verify(c.Actor, origin.Custodian, c.Kind, n.Now))
	case "event":
		worker := e.Worker
		if worker == "" {
			worker = "-"
		}
		return row(c.ID, "%s:%s:%d:%s:%d:%s:%d:%d", e.Origin, e.Reporter, e.Opened, e.Status, e.Target, worker, e.Cost, e.Closed)
	case "finding":
		if e.Status != "closed" {
			return result("conflict")
		}
		value := fmt.Sprintf("%s:%s:%d:%d:%d:%d", origin.Asset, origin.Unit, e.Opened, e.Closed, e.excess(e.Closed), e.Cost)
		if c.Version != 1 {
			value += ":" + strconv.FormatInt(int64(e.Closed-e.Opened)*origin.Rate, 10)
		}
		return projection(map[string]string{c.ID: value})
	default:
		return result("unknown")
	}
}
