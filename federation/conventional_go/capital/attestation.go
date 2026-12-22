package capital

import (
	"fmt"

	"network/wire"
)

type attestation struct {
	Period, Statements, Corrections int
	Gross                           int64
	Preparer, Status                string
}

func (b *cashBook) propose(c wire.Command) wire.Result {
	if b.Closes[c.ID] != nil {
		return code("duplicate")
	}
	if b.Pending != "" {
		return code("pending")
	}
	a := &attestation{Period: b.Period, Preparer: c.Actor, Status: "proposed"}
	for _, s := range b.Statements {
		if s.Period != b.Period {
			continue
		}
		if s.Status != "verified" {
			return code("incomplete")
		}
		a.Statements++
		a.Gross += s.Principal
	}
	if a.Statements == 0 {
		return code("empty")
	}
	for _, t := range b.Tickets {
		if t.Period == b.Period {
			a.Corrections++
		}
	}
	b.Closes[c.ID], b.Pending = a, c.ID
	return code("ok")
}

func (b *cashBook) closePeriod(c wire.Command, call wire.Call) wire.Result {
	if c.Op == "propose" {
		return b.propose(c)
	}
	a := b.Closes[c.ID]
	if a == nil {
		return code("missing")
	}
	switch c.Op {
	case "register":
		return row(c.ID, "%d:%s:%d:%d:%d:%s", a.Period, a.Preparer, a.Statements, a.Corrections, a.Gross, a.Status)
	case "history":
		if a.Status != "sealed" {
			return code("conflict")
		}
		rows := make(map[string]string)
		for id, p := range b.Evidence {
			if b.Statements[p.Statement].Period == a.Period {
				rows[id] = fmt.Sprintf("%s:%s:%d:%s", p.Statement, p.Kind, p.Amount, p.Status)
			}
		}
		return wire.Result{Code: "ok", Rows: rows}
	}
	if a.Status != "proposed" {
		return code("conflict")
	}
	if c.Op == "abandon" {
		if c.Actor != a.Preparer {
			return code("denied")
		}
		a.Status, b.Pending = "abandoned", ""
		return code("ok")
	}
	if c.Actor == a.Preparer {
		return code("separation")
	}
	for _, s := range b.Statements {
		if s.Period == a.Period && c.Actor == s.Reconciler {
			return code("separation")
		}
	}
	r := contact(call, "charter", wire.Command{Op: "sign", ID: c.ID, Actor: c.Actor, Ref: c.Ref, Site: c.Site, Key: "control", Kind: "audit", Amount: a.Statements})
	if r.Code != "ok" {
		return r
	}
	a.Status, b.Pending = "sealed", ""
	b.Period++
	return code("ok")
}
