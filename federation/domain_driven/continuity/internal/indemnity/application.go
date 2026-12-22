package indemnity

import (
	"fmt"
	"network/group/continuity/internal/snapshot"
	"network/wire"
	"strconv"
)

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return snapshot.Run("cover/1", previous, newPortfolio, func(b *portfolio) wire.Result {
		return execute(b, c, gateway{call})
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

func execute(b *portfolio, c wire.Command, g gateway) wire.Result {
	switch c.Op {
	case "advance":
		return result(b.advance(c.Day))
	case "quote":
		offer := terms{Unit: c.Site, Underwriter: c.Actor, Limit: int64(c.Amount), Share: int64(c.Tax), Deductible: int64(c.Units)}
		return result(b.quote(c.ID, offer, g.activeUnit))
	case "notify":
		return result(b.notify(c.ID, c.Ref, c.Key, c.Actor, g.finding))
	case "bind", "lapse", "close", "policy", "exposure", "statement":
		p := b.Policies[c.ID]
		if p == nil {
			return result("missing")
		}
		return policyRequest(p, b.Today, c, g)
	case "adjust", "respond", "arbitrate", "withdraw", "authorize", "clear", "apply", "claim", "history", "loss", "payments":
		p, claim := b.locate(c.ID)
		if claim == nil {
			return result("missing")
		}
		return claimRequest(b, p, claim, c, g)
	default:
		return result("unknown")
	}
}

func policyRequest(p *policy, today int, c wire.Command, g gateway) wire.Result {
	switch c.Op {
	case "bind":
		return result(p.bind(c.ID, c.Actor, c.Ref, today, c.Day, g.sign))
	case "lapse":
		return result(p.lapse(today))
	case "close":
		return result(p.close(today))
	case "policy":
		t := p.Terms
		return row(c.ID, "%s:%s:%d:%d:%d:%s:%d:%d", t.Unit, t.Underwriter, t.Limit, t.Share, t.Deductible, p.Status, p.Start, p.End)
	case "exposure":
		reserved, paid, available := p.exposure()
		return row(c.ID, "%d:%d:%d", reserved, paid, available)
	case "statement":
		if p.Status != "closed" {
			return result("conflict")
		}
		denied, paid, unused, loss := p.totals()
		return row(c.ID, "%d:%d:%d:%d:%d", len(p.Claims), denied, paid, unused, loss)
	default:
		return result("unknown")
	}
}

func claimRequest(b *portfolio, p *policy, q *claim, c wire.Command, g gateway) wire.Result {
	switch c.Op {
	case "adjust":
		return result(p.adjust(q, c.Actor, int64(c.Amount)))
	case "respond":
		return result(q.respond(c.Actor, c.Kind))
	case "arbitrate":
		return result(q.arbitrate(c.Actor, p.Terms.Underwriter, c.Kind))
	case "withdraw":
		return result(q.withdraw(c.Actor))
	case "authorize":
		return result(p.authorize(c.ID, q, c.Actor, c.Ref, g.sign))
	case "clear":
		return result(q.clear())
	case "apply":
		return result(b.apply(q, c.Ref, g.remittance))
	case "claim":
		adjuster := q.adjuster()
		if adjuster == "" {
			adjuster = "-"
		}
		return row(c.ID, "%s:%s:%s:%s:%s:%d:%d:%d", q.Policy, q.Event, q.Claimant, q.Status, adjuster, q.Reserved, q.paid(), len(q.History))
	case "loss":
		f := q.Finding
		return row(c.ID, "%s:%d:%d:%d:%d", f.Asset, f.Opened, f.Closed, f.Cost, f.Loss)
	case "history":
		rows := make(map[string]string)
		for i, a := range q.History {
			rows[strconv.Itoa(i+1)] = fmt.Sprintf("%s:%d:%d:%d", a.Adjuster, a.Allowed, a.Calculated, a.Reserved)
		}
		return projection(rows)
	case "payments":
		rows := make(map[string]string)
		for id, amount := range q.Payments {
			rows[id] = strconv.FormatInt(amount, 10)
		}
		return projection(rows)
	default:
		return result("unknown")
	}
}
