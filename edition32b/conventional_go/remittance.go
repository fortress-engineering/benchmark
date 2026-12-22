package main

import (
	"strconv"
	"strings"

	"network/wire"
)

func (i *invoice) remit(id string, gross int, call wire.Call) wire.Result {
	if i.Status == "sent" || i.Status == "paid" {
		return result("ok")
	}
	if i.Status != "approved" {
		return result("conflict")
	}
	reply := contact(call, "merchant", wire.Command{
		Op: "payout", ID: "P:" + id, Amount: gross, Actor: i.Approver,
	})
	// A duplicate confirms a prior attempt under the exclusive payout ID.
	if reply.Code != "ok" && reply.Code != "duplicate" {
		return reply
	}
	i.Status = "sent"
	return result("ok")
}

func (s *supplyState) clearInvoice(id string, i *invoice, d *consignment, p *purchase, call wire.Call) wire.Result {
	if i.Status == "paid" {
		return result("ok")
	}
	if i.Status != "sent" {
		return result("conflict")
	}
	key := "P:" + id
	reply := contact(call, "merchant", wire.Command{Op: "payment", ID: key})
	if reply.Code != "ok" {
		return reply
	}
	fields := strings.Split(reply.Rows[key], ":")
	if len(fields) != 9 {
		return result("disputed")
	}
	if fields[4] != "settled" {
		return result("waiting")
	}
	if fields[0] != "payout" || fields[2] != strconv.Itoa(d.Gross) || fields[5] != i.Approver {
		return result("disputed")
	}
	i.Status, i.PaidDay = "paid", s.Today
	p.Paid += d.Units
	if p.Paid == p.Units {
		p.Status = "complete"
		s.Vendors[p.Vendor].Exposure -= p.Gross
	}
	return result("ok")
}
