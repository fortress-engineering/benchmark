// Package model defines a sender's numbered returns and verified schedules.
package model

import (
	"fmt"
	"sort"
	"strings"
)

type Sender struct {
	Unit, Company, Officer, Status string
	Protocol, LastSerial           int
}

func (s *Sender) Suspend() string {
	if s.Status != "enabled" {
		return "conflict"
	}
	s.Status = "suspended"
	return ""
}

func (s *Sender) Restore() string {
	if s.Status != "suspended" {
		return "conflict"
	}
	s.Status = "enabled"
	return ""
}

func (s *Sender) Modernize() string {
	if s.Protocol != 1 {
		return "conflict"
	}
	s.Protocol = 2
	return ""
}

func (s *Sender) Prepare(id, parent, actor string, period int) (*Return, string) {
	if s.Status != "enabled" {
		return nil, "conflict"
	}
	if period < 1 || period > 365000 {
		return nil, "invalid"
	}
	if actor == s.Officer {
		return nil, "separation"
	}
	return &Return{Sender: id, Period: period, Parent: parent, Preparer: actor, Protocol: s.Protocol, Status: "draft"}, ""
}

type Return struct {
	Sender, Preparer, Parent, Status, Reason string
	Period, Protocol, Serial, Count          int
	Payload                                  string
}

func (r *Return) Void() string {
	if r.Status != "draft" && r.Status != "rejected" {
		return "conflict"
	}
	r.Status = "void"
	return ""
}

type Item struct {
	ID, Return, Kind, Key, Status string
	A, B                          int64
}

// Evidence contains the observed source values before eligibility checks.
type Evidence struct {
	Company, Status                                  string
	Period                                           int
	Gross, Withheld, Duty, VAT, Penalty, Corrections int64
	PrincipalDue, FeeDue, ObservedPaid, WrittenOff   int64
}

func (i *Item) Verify(e Evidence, company string, r *Return) string {
	var a, b int64
	switch i.Kind {
	case "wages":
		if e.Status != "closed" {
			return "waiting"
		}
		if e.Company != company || e.Period != r.Period {
			return "mismatch"
		}
		a, b = e.Gross, e.Withheld
	case "imports":
		if e.Status != "closed" {
			return "waiting"
		}
		a, b = e.Duty+e.VAT, e.Penalty
	case "clearing":
		if e.Status != "sealed" {
			return "waiting"
		}
		if e.Period != r.Period {
			return "mismatch"
		}
		a, b = e.Gross, e.Corrections
	case "credit":
		if e.PrincipalDue != 0 || e.FeeDue != 0 {
			return "waiting"
		}
		a, b = e.ObservedPaid, e.WrittenOff
	default:
		return "invalid"
	}
	if a < 0 || a > 1e12 || b < 0 || b > 1e12 {
		return "invalid"
	}
	if r.Protocol == 1 && (a > 999999999 || b > 999999999 || i.Kind == "credit") {
		return "upgrade"
	}
	i.A, i.B, i.Status = a, b, "included"
	return ""
}

// Submit freezes the original byte sequence even if the sender modernizes
// between submission and an exchange retry.
func (r *Return) Submit(s *Sender, items []*Item) string {
	if r.Status != "draft" {
		return "conflict"
	}
	if len(items) == 0 {
		return "empty"
	}
	if len(items) > 64 {
		return "limit"
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind == items[j].Kind {
			return items[i].Key < items[j].Key
		}
		return items[i].Kind < items[j].Kind
	})
	parent := r.Parent
	if parent == "" {
		parent = "-"
	}
	s.LastSerial++
	r.Serial, r.Count = s.LastSerial, len(items)
	var envelope strings.Builder
	fmt.Fprintf(&envelope, "%d,%s,%d,%d,%s,%d", r.Protocol, r.Sender, r.Serial, r.Period, parent, r.Count)
	for _, item := range items {
		fmt.Fprintf(&envelope, ";%s,%s,%d,%d", item.Kind, item.Key, item.A, item.B)
		if r.Protocol == 2 {
			envelope.WriteString("," + item.ID)
		}
	}
	r.Status, r.Payload = "submitted", envelope.String()
	return ""
}

func (r *Return) Decide(status, reason string, parent *Return) string {
	if r.Status != "pending" {
		return "conflict"
	}
	switch status {
	case "pending":
		return "waiting"
	case "rejected":
		r.Status, r.Reason = "rejected", reason
	case "accepted":
		r.Status = "accepted"
		if parent != nil {
			parent.Status = "superseded"
		}
	default:
		return "corrupt"
	}
	return ""
}
