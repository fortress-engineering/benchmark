package capital

import (
	"encoding/json"

	"network/wire"
)

type cashBook struct {
	Today, Period int
	Pending       string
	Statements    map[string]*statement
	Evidence      map[string]*proof
	Cases         map[string]*investigation
	Tickets       map[string]*ticket
	Closes        map[string]*attestation
}

type statement struct {
	Period                              int
	Facility, Maker, Reconciler, Status string
	Principal                           int64
}

type proof struct {
	Statement, Kind, Key, Status, Reviewer string
	Amount                                 int64
}

// Control processes one command on the reconciliation register.
func Control(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var b cashBook
	if previous == nil {
		b = cashBook{
			Today: 1, Period: 1, Statements: make(map[string]*statement),
			Evidence: make(map[string]*proof), Cases: make(map[string]*investigation),
			Tickets: make(map[string]*ticket), Closes: make(map[string]*attestation),
		}
	} else {
		if err := json.Unmarshal(previous, &b); err != nil {
			panic(err)
		}
		if b.Today < 1 || b.Today > 365000 || b.Period < 1 || b.Statements == nil || b.Evidence == nil || b.Cases == nil || b.Tickets == nil || b.Closes == nil {
			panic("invalid control snapshot")
		}
	}
	return finish(previous, &b, b.execute(c, call))
}

func (b *cashBook) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= b.Today {
			return code("stale")
		}
		if c.Day > 365000 {
			return code("invalid")
		}
		b.Today = c.Day
	case "period":
		return row("current", "%d:%d:%s", b.Period, b.Today, identifier(b.Pending))
	case "import":
		if b.Statements[c.ID] != nil {
			return code("duplicate")
		}
		if b.Pending != "" {
			return code("pending")
		}
		transfer, r := lookup(call, "treasury", "wire", c.ID, 8)
		if r.Code != "ok" {
			return r
		}
		if transfer[7] != "final" {
			return code("waiting")
		}
		b.Statements[c.ID] = &statement{
			Period: b.Period, Facility: transfer[0], Principal: number(transfer[1]), Maker: transfer[4],
			Reconciler: c.Actor, Status: "unmatched",
		}
	case "evidence":
		return b.addProof(c, call)
	case "statement":
		s := b.Statements[c.ID]
		if s == nil {
			return code("missing")
		}
		count, applied := b.accepted(c.ID)
		return row(c.ID, "%d:%s:%d:%s:%s:%s:%d:%d:%d",
			s.Period, s.Facility, s.Principal, s.Maker, s.Reconciler, s.Status, count, applied, applied-s.Principal)
	case "proof":
		p := b.Evidence[c.ID]
		if p == nil {
			return code("missing")
		}
		return row(c.ID, "%s:%s:%s:%d:%s:%s", p.Statement, p.Kind, p.Key, p.Amount, p.Status, identifier(p.Reviewer))
	case "open", "escalate", "reject", "resolve", "case", "queue":
		return b.investigate(c)
	case "action", "ticket", "approve":
		return b.review(c)
	case "propose", "abandon", "seal", "register", "history":
		return b.closePeriod(c, call)
	default:
		return code("unknown")
	}
	return code("ok")
}

func (b *cashBook) accepted(id string) (count int, total int64) {
	for _, p := range b.Evidence {
		if p.Statement == id && p.Status == "accepted" {
			count++
			total += p.Amount
		}
	}
	return count, total
}

func (b *cashBook) matches(id string) bool {
	count, total := b.accepted(id)
	return count == 1 && total == b.Statements[id].Principal
}

func (b *cashBook) addProof(c wire.Command, call wire.Call) wire.Result {
	if b.Evidence[c.ID] != nil {
		return code("duplicate")
	}
	s := b.Statements[c.Ref]
	if s == nil {
		return code("missing")
	}
	if s.Status == "verified" {
		return code("conflict")
	}
	if c.Actor != s.Reconciler {
		return code("denied")
	}
	switch c.Kind {
	case "payroll", "duty", "advance", "recourse":
	default:
		return code("invalid")
	}
	for _, p := range b.Evidence {
		if p.Kind == c.Kind && p.Key == c.Key {
			return code("duplicate")
		}
	}
	amount, r := posting(call, c)
	if r.Code != "ok" {
		return r
	}
	b.Evidence[c.ID] = &proof{Statement: c.Ref, Kind: c.Kind, Key: c.Key, Amount: amount, Status: "accepted"}
	// During investigation only the assigned investigator can resolve it.
	if s.Status != "investigating" {
		s.Status = "flagged"
		if b.matches(c.Ref) {
			s.Status = "matched"
		}
	}
	return code("ok")
}

// Match the wire here, preserving the actual amount even when it differs
// from the statement. A collection without a wire cannot prove recourse.
func posting(call wire.Call, c wire.Command) (int64, wire.Result) {
	var id, amount string
	switch c.Kind {
	case "payroll":
		fields, r := lookup(call, "payroll", "payment", c.Key, 5)
		if r.Code != "ok" {
			return 0, r
		}
		if fields[3] != "paid" {
			return 0, code("waiting")
		}
		id, amount = fields[4], fields[2]
	case "duty":
		fields, r := lookup(call, "customs", "payment", c.Key, 4)
		if r.Code != "ok" {
			return 0, r
		}
		id, amount = fields[1], fields[2]
	case "advance":
		fields, r := lookup(call, "factor", "loan", c.Key, 13)
		if r.Code != "ok" {
			return 0, r
		}
		if fields[11] == "-" {
			return 0, code("waiting")
		}
		id, amount = fields[11], fields[10]
	case "recourse":
		fields, r := lookup(call, "factor", "recovery", c.Key, 7)
		if r.Code != "ok" {
			return 0, r
		}
		id, amount = fields[2], fields[3]
	default:
		return 0, code("invalid")
	}
	if id != c.Ref {
		return 0, code("mismatch")
	}
	return number(amount), code("ok")
}
