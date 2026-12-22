package subscription

import (
	"strconv"
	"strings"

	"network/wire"
)

type contract struct {
	Device, Order, Owner, Status string
	Next, LastInvoice            string
	Stop                         bool
	Cycle                        cycle
}

type cycle struct {
	Plan                      string
	Number, Start, End, Units int
}

type device struct{ order, owner, status string }

func readDevice(id string, call wire.Call) (device, string) {
	r := contact(call, "service", wire.Command{Op: "device", ID: id, Version: 2})
	if r.Code != "ok" {
		return device{}, r.Code
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != 9 {
		return device{}, "disputed"
	}
	return device{order: fields[0], owner: fields[2], status: fields[5]}, "ok"
}

func (s *state) apply(c wire.Command, call wire.Call) wire.Result {
	if s.Contracts[c.ID] != nil {
		return result("duplicate")
	}
	p := s.Plans[c.Key]
	if p == nil {
		return result("missing")
	}
	if p.Status != "sealed" {
		return result("conflict")
	}
	d, code := readDevice(c.Ref, call)
	if code != "ok" {
		return result(code)
	}
	if d.owner != c.Actor {
		return result("forbidden")
	}
	if d.status != "active" {
		return result("inactive")
	}
	for _, sub := range s.Contracts {
		if sub.Device == c.Ref && sub.Status != "cancelled" && sub.Status != "ended" {
			return result("duplicate")
		}
	}
	s.Contracts[c.ID] = &contract{Device: c.Ref, Owner: c.Actor, Order: d.order, Status: "pending", Cycle: cycle{Plan: c.Key}}
	return result("ok")
}

func (s *state) activate(sub *contract, call wire.Call) wire.Result {
	if sub.Status != "pending" {
		return result("conflict")
	}
	r := contact(call, "merchant", wire.Command{Op: "entitlement", ID: sub.Order, Version: 2})
	if r.Code != "ok" {
		return r
	}
	f := strings.Split(r.Rows[sub.Order], ":")
	if len(f) != 5 {
		return result("disputed")
	}
	if f[0] != s.Plans[sub.Cycle.Plan].SKU {
		return result("mismatch")
	}
	remaining, err := strconv.Atoi(f[2])
	if err != nil {
		return result("disputed")
	}
	if remaining <= 0 {
		return result("ineligible")
	}
	return s.start(sub, sub.Cycle.Plan)
}

func (s *state) renew(sub *contract, call wire.Call) wire.Result {
	if sub.Status != "paused" || sub.Stop {
		return result("conflict")
	}
	if s.Invoices[sub.LastInvoice].balance() != 0 {
		return result("balance")
	}
	d, code := readDevice(sub.Device, call)
	if code != "ok" {
		return result(code)
	}
	if d.owner != sub.Owner || d.status != "active" {
		return result("ineligible")
	}
	plan := sub.Cycle.Plan
	if sub.Next != "" {
		plan = sub.Next
	}
	return s.start(sub, plan)
}

// Withdrawal does not invalidate commitments made while sealed.
func (s *state) start(sub *contract, plan string) wire.Result {
	end := s.Today + s.Plans[plan].Duration - 1
	if end >= lastDay {
		return result("horizon")
	}
	sub.Cycle = cycle{Plan: plan, Number: sub.Cycle.Number + 1, Start: s.Today, End: end}
	sub.Next = ""
	sub.Status = "active"
	return result("ok")
}

func (s *state) manage(sub *contract, c wire.Command, call wire.Call) wire.Result {
	current := sub.Cycle
	switch c.Op {
	case "activate":
		return s.activate(sub, call)
	case "renew":
		return s.renew(sub, call)
	case "estimate":
		if current.Number == 0 {
			return result("conflict")
		}
		return s.Plans[current.Plan].price(current.Units).row(c.ID)
	case "contract":
		stop := 0
		if sub.Stop {
			stop = 1
		}
		fields := []any{sub.Device, sub.Order, sub.Owner, sub.Status, current.Plan, sub.Next, stop, current.Number}
		if c.Version != 1 {
			fields = append(fields, current.Start, current.End)
		}
		return row(c.ID, fields...)
	case "cancel":
		if sub.Status != "pending" {
			return result("conflict")
		}
		if sub.Owner != c.Actor {
			return result("forbidden")
		}
		sub.Status = "cancelled"
	case "stop":
		if sub.Status != "active" && sub.Status != "paused" {
			return result("conflict")
		}
		if sub.Owner != c.Actor {
			return result("forbidden")
		}
		sub.Stop = true
	case "terminate":
		if sub.Status != "paused" || !sub.Stop {
			return result("conflict")
		}
		sub.Status = "ended"
	case "change":
		if sub.Status != "active" {
			return result("conflict")
		}
		if sub.Owner != c.Actor {
			return result("forbidden")
		}
		p := s.Plans[c.Ref]
		if p == nil {
			return result("missing")
		}
		if p.Status != "sealed" {
			return result("conflict")
		}
		if c.Ref == current.Plan || p.SKU != s.Plans[current.Plan].SKU {
			return result("mismatch")
		}
		sub.Next = c.Ref
	}
	return result("ok")
}
