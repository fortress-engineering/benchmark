package main

import (
	"network/accounting"
	"network/closing"
	"network/decision"
	"network/journals"
	"network/wire"
)

func init() { wire.Register("ledger", ledger) }

type generalLedger struct {
	Chart     accounting.Chart
	Centers   accounting.Centers
	Grants    accounting.Mandates
	Register  journals.Register
	Templates journals.Templates
	Books     closing.Books
}

func ledger(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	l := generalLedger{
		Chart: accounting.Chart{}, Centers: accounting.Centers{}, Grants: accounting.Mandates{},
		Register: journals.New(), Templates: journals.NewTemplates(), Books: closing.New(),
	}
	restore(previous, &l)
	if result, ok := l.read(c); ok {
		return previous, result
	}
	d := l.execute(c, ledgerGateway{gateway{call}})
	return commit(previous, &l, answer(d))
}

func (l *generalLedger) execute(c wire.Command, peer journals.Evidence) decision.Code {
	id, ref, actor, period := c.ID, c.Ref, c.Actor, l.Books.Current
	r := l.Register
	j := r.Entries[id]
	switch c.Op {
	case "group":
		return l.Chart.Group(id, c.Kind, ref, period)
	case "account":
		return l.Chart.Account(id, ref, period)
	case "freeze", "restore":
		return l.Chart[id].Freeze(c.Op == "freeze")
	case "center":
		return l.Centers.Open(id, actor)
	case "grant":
		return l.Grants.Grant(id, ref, c.Kind, c.Day, period)
	case "revoke":
		return l.Grants[id].Revoke()
	case "budget":
		return l.Centers[id].SetBudget(c.Day, period, c.Amount, actor)
	case "journal":
		return r.Begin(id, ref, actor, c.Day, period, l.Centers, l.Grants)
	case "line":
		return r.Line(id, ref, c.Key, c.Amount, l.Chart)
	case "redact":
		return r.Redact(id)
	case "weights":
		return l.Templates.Add(id, ref, c.Key, c.Units, l.Chart)
	case "distribute":
		return r.Distribute(id, ref, l.Templates.Weights[c.Key], c.Amount)
	case "void":
		return j.Void(actor)
	case "submit":
		return j.Submit(actor, l.Grants)
	case "attach":
		return r.Attach(id, c.Kind, ref, peer)
	case "approve":
		if d := j.Approve(actor, l.Grants, l.Centers, l.Chart); d != decision.OK {
			return d
		}
		l.Books.Post(j, l.Chart)
		return decision.OK
	case "close":
		return l.Books.Close(c.Day, actor, l.Grants, r)
	case "correction":
		return r.Adjust(id, ref, actor, "correction", period, l.Grants)
	case "reverse":
		return r.Adjust(id, ref, actor, "reversal", period, l.Grants)
	}
	return decision.Unknown
}
