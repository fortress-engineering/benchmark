// Package reporting binds the two reporting applications to the network.
// Each handler has its own snapshot and observes peers only through wire.Call.
package reporting

import (
	"fmt"
	"strings"

	"network/group/reporting/internal/books"
	"network/wire"
)

func row(values ...any) string {
	fields := make([]string, len(values))
	for i, v := range values {
		fields[i] = fmt.Sprint(v)
		if fields[i] == "" {
			fields[i] = "-"
		}
	}
	return strings.Join(fields, ":")
}

type rows map[string]string

func Recognition(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	ledger := loadLedger(previous)
	projection, failure := recognize(ledger, c, peers{call})
	if failure != "" {
		return previous, wire.Result{Code: failure}
	}
	if projection == nil {
		return saveLedger(ledger), wire.Result{Code: "ok"}
	}
	return previous, wire.Result{Code: "ok", Rows: projection}
}

func recognize(l *books.Ledger, c wire.Command, p peers) (rows, string) {
	id := c.ID
	switch c.Op {
	case "book":
		return nil, l.Register(id, c.Ref, c.Actor, p)
	case "lock", "unlock":
		return nil, l.Lock(id, c.Op == "lock")
	case "advance":
		return nil, l.Advance(c.Day)
	case "acquire":
		return nil, l.Acquire(id, c.Ref, c.Key, c.Kind, c.Actor, p)
	case "cancel":
		return nil, l.Cancel(id, c.Actor)
	case "split":
		return nil, l.Split(id, c.Ref, int64(c.Amount), c.Day, c.Units, c.Kind)
	case "remove":
		return nil, l.Remove(id)
	case "submit":
		return nil, l.Submit(id)
	case "authorize":
		return nil, l.Authorize(id, c.Key, c.Actor, p)
	case "return":
		return nil, l.Return(id, p)
	case "deliver":
		return nil, l.Deliver(id, c.Day)
	case "cut":
		return nil, l.Cut(id, c.Day)
	case "calculate":
		return nil, l.Calculate(id, c.Ref, c.Key)
	case "seal", "abandon":
		return nil, l.Finish(id, c.Op == "seal")
	case "migrate":
		return nil, l.Migrate()
	case "propose":
		return nil, l.Propose(id, c.Ref, c.Actor, int64(c.Amount))
	case "reject", "apply":
		return nil, l.Decide(id, c.Actor, c.Op == "apply")
	case "calendar":
		return rows{"schema": row(l.Schema, l.Today, l.Closed, l.OpenCut)}, ""
	case "owner":
		b := l.Books[id]
		if b == nil {
			return nil, "missing"
		}
		return rows{id: row(b.Unit, b.Company, b.Controller, b.Status)}, ""
	case "origin":
		a := l.Agreements[id]
		if a == nil {
			return nil, "missing"
		}
		return rows{id: row(a.Book, a.Kind, a.Key, a.Maker, l.Prices[id].Original, a.Status)}, ""
	case "line":
		v := l.Lines[id]
		if v == nil {
			return nil, "missing"
		}
		result := row(v.Agreement, v.Price, v.Start, v.End, v.Kind, v.Status, v.Allocation)
		if c.Version != 1 {
			result = row(result, v.Delivery)
		}
		return rows{id: result}, ""
	case "period":
		cut := l.Cuts[id]
		if cut == nil {
			return nil, "missing"
		}
		return rows{id: row(cut.Day, cut.Status, len(cut.Included), len(cut.ByLine))}, ""
	case "movement":
		e := l.Entries[id]
		if e == nil {
			return nil, "missing"
		}
		return rows{id: row(e.Cut, e.Line, e.Delta, e.Target, e.Status)}, ""
	case "position":
		price := l.Prices[id]
		if price == nil {
			return nil, "missing"
		}
		earned := l.Revenue(id)
		return rows{id: row(price.Current, earned, price.Current-earned)}, ""
	case "offer":
		if l.Schema < 2 {
			return nil, "upgrade"
		}
		proposal := l.Proposals[id]
		if proposal == nil {
			return nil, "missing"
		}
		return rows{id: row(proposal.Agreement, proposal.Actor, proposal.Amount, proposal.Revision, proposal.Status)}, ""
	case "revision":
		if l.Schema < 2 {
			return nil, "upgrade"
		}
		price := l.Prices[id]
		if price == nil {
			return nil, "missing"
		}
		return rows{id: row(price.Revision, price.Current, price.Original)}, ""
	case "roll":
		postings, failure := l.Roll(id)
		if failure != "" {
			return nil, failure
		}
		result := rows{}
		for key, v := range postings {
			result[key] = row(v.Book, v.Agreement, v.Line, v.Delta)
		}
		return result, ""
	default:
		return nil, "unknown"
	}
}
