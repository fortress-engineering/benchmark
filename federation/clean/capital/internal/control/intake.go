// Package control coordinates cash reconciliation and approval. The sources
// provide observations only. Their operational books are never rewritten.
package control

import "network/group/capital/internal/matching"

type Settlement struct {
	Facility, Maker, Status string
	Principal               int64
}

type Receipt struct {
	Wire, Status string
	Amount       int64
}

type Sources interface {
	Settlement(id string) (Settlement, string)
	Payroll(key string) (Receipt, string)
	Duty(key string) (Receipt, string)
	AdvancePayment(key string) (Receipt, string)
	Recourse(key string) (Receipt, string)
	SignAudit(id, actor, mandate, site string, count int) string
}

type Office struct {
	*matching.Register
	Peers Sources
}

func (o Office) Import(id, actor string) string {
	if o.Statements[id] != nil {
		return "duplicate"
	}
	if o.Pending != "" {
		return "pending"
	}
	payment, fail := o.Peers.Settlement(id)
	if fail != "" {
		return fail
	}
	if payment.Status != "final" {
		return "waiting"
	}
	o.Statements[id] = &matching.Statement{
		Period: o.Period, Facility: payment.Facility, Principal: payment.Principal,
		Maker: payment.Maker, Reconciler: actor, Status: "unmatched",
	}
	return ""
}

func (o Office) Evidence(id, statement, kind, key, actor string) string {
	if o.Proofs[id] != nil {
		return "duplicate"
	}
	s := o.Statements[statement]
	if s == nil {
		return "missing"
	}
	if s.Status == "verified" {
		return "conflict"
	}
	if s.Reconciler != actor {
		return "denied"
	}
	var read func(string) (Receipt, string)
	switch kind {
	case "payroll":
		read = o.Peers.Payroll
	case "duty":
		read = o.Peers.Duty
	case "advance":
		read = o.Peers.AdvancePayment
	case "recourse":
		read = o.Peers.Recourse
	default:
		return "invalid"
	}
	if o.Recorded(kind, key) {
		return "duplicate"
	}
	receipt, fail := read(key)
	if fail != "" {
		return fail
	}
	if kind == "payroll" && receipt.Status != "paid" || kind == "advance" && receipt.Wire == "" {
		return "waiting"
	}
	if receipt.Wire != statement {
		return "mismatch"
	}
	o.Proofs[id] = &matching.Evidence{
		Statement: statement, Kind: kind, Key: key, Amount: receipt.Amount, Status: "accepted",
	}
	if s.Status != "investigating" {
		s.Status = o.Allocation(statement).Status()
	}
	return ""
}

func (o Office) Approve(id, actor string) string {
	s := o.Statements[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "matched" {
		return "conflict"
	}
	if s.Participant(actor) || o.Investigator(id, actor) {
		return "separation"
	}
	if o.NeedsRemedy(id) {
		return "remedy"
	}
	s.Status = "verified"
	return ""
}
