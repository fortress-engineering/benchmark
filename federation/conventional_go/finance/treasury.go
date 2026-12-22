package finance

import (
	"encoding/json"
	"strings"

	"network/wire"
)

type treasury struct {
	Today     int
	Pockets   map[string]*pocket
	Deposits  map[string]bool
	Corridors map[string]*corridor
	Wires     map[string]*transfer
}

type funds struct{ Cash, Reserved, Incoming, Blocked int }

type pocket struct {
	Unit, Company, Channel, Status string
	funds
}

func (p *pocket) available() int { return p.Cash - p.Reserved - p.Blocked }

type corridor struct {
	Source, Target  string
	Limit, Rate     int
	Status          string
	Exposure, Tolls int
}

// Treasury owns pocket balances and keeps outstanding wires across restarts.
func Treasury(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var t treasury
	if previous == nil {
		t.Today = 1
		t.Pockets = make(map[string]*pocket)
		t.Deposits = make(map[string]bool)
		t.Corridors = make(map[string]*corridor)
		t.Wires = make(map[string]*transfer)
	} else {
		if err := json.Unmarshal(previous, &t); err != nil {
			panic(err)
		}
		if !date(t.Today) || t.Pockets == nil || t.Deposits == nil || t.Corridors == nil || t.Wires == nil {
			panic("invalid treasury snapshot")
		}
	}
	return finish(previous, &t, t.execute(c, call))
}

func contact(call wire.Call, service string, c wire.Command) wire.Result {
	reply := call(service, c)
	if reply.Code == "lost" || reply.Code == "offline" {
		return status("deferred")
	}
	return reply
}

func (t *treasury) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		return advance(&t.Today, c.Day)
	case "pocket":
		if t.Pockets[c.ID] != nil {
			return status("duplicate")
		}
		reply := contact(call, "charter", wire.Command{Op: "unit", ID: c.Ref})
		if reply.Code != "ok" {
			return reply
		}
		unit := strings.Split(reply.Rows[c.Ref], ":")
		if len(unit) != 4 || unit[3] != "active" {
			return status("conflict")
		}
		t.Pockets[c.ID] = &pocket{Unit: c.Ref, Company: unit[0], Channel: c.Kind, Status: "open"}
	case "deposit":
		if t.Deposits[c.ID] {
			return status("duplicate")
		}
		p := t.Pockets[c.Ref]
		if p == nil {
			return status("missing")
		}
		if p.Status != "open" {
			return status("conflict")
		}
		if !positive(c.Amount) {
			return status("invalid")
		}
		p.Cash += c.Amount
		t.Deposits[c.ID] = true
	case "suspend", "reopen", "position":
		p := t.Pockets[c.ID]
		if p == nil {
			return status("missing")
		}
		if c.Op == "position" {
			return row(c.ID, p.Unit, p.Company, p.Channel, p.Status, p.Cash, p.Reserved, p.Incoming, p.Blocked, p.available())
		}
		if c.Op == "suspend" {
			if p.Status != "open" {
				return status("conflict")
			}
			p.Status = "suspended"
		} else {
			if p.Status != "suspended" {
				return status("conflict")
			}
			p.Status = "open"
		}
	case "balance":
		return t.balance()
	case "corridor":
		return t.openCorridor(c)
	case "amend", "stop", "start", "route":
		return t.manageCorridor(c)
	case "draft":
		return t.draft(c)
	case "reserve", "approve", "cancel", "submit", "transmit", "locate",
		"settle", "accept", "dispute", "uphold", "recall", "compensate", "wire", "reconcile":
		return t.process(c, call)
	default:
		return status("unknown")
	}
	return status("ok")
}

func (t *treasury) balance() wire.Result {
	totals := make(map[string]funds)
	for _, p := range t.Pockets {
		v := totals[p.Company]
		v.Cash += p.Cash
		v.Reserved += p.Reserved
		v.Incoming += p.Incoming
		v.Blocked += p.Blocked
		totals[p.Company] = v
	}
	records := make(map[string]string)
	for company, v := range totals {
		records[company] = columns(v.Cash, v.Reserved, v.Incoming, v.Blocked)
	}
	return rows(records)
}

func validPricing(c wire.Command) bool {
	return positive(c.Amount) && c.Tax >= 0 && c.Tax <= 10_000
}

func (t *treasury) openCorridor(c wire.Command) wire.Result {
	if t.Corridors[c.ID] != nil {
		return status("duplicate")
	}
	source, target := t.Pockets[c.Ref], t.Pockets[c.Key]
	if source == nil || target == nil {
		return status("missing")
	}
	if source.Company == target.Company {
		return status("domestic")
	}
	if source.Channel != target.Channel {
		return status("mismatch")
	}
	for _, r := range t.Corridors {
		if r.Source == c.Ref && r.Target == c.Key {
			return status("duplicate")
		}
	}
	if !validPricing(c) {
		return status("invalid")
	}
	t.Corridors[c.ID] = &corridor{Source: c.Ref, Target: c.Key, Limit: c.Amount, Rate: c.Tax, Status: "active"}
	return status("ok")
}

func (t *treasury) manageCorridor(c wire.Command) wire.Result {
	r := t.Corridors[c.ID]
	if r == nil {
		return status("missing")
	}
	switch c.Op {
	case "route":
		return row(c.ID, r.Source, r.Target, r.Limit, r.Rate, r.Status, r.Exposure, r.Tolls)
	case "amend":
		if !validPricing(c) {
			return status("invalid")
		}
		if c.Amount < r.Exposure {
			return status("exposure")
		}
		r.Limit, r.Rate = c.Amount, c.Tax
	case "stop":
		if r.Status != "active" {
			return status("conflict")
		}
		r.Status = "stopped"
	case "start":
		if r.Status != "stopped" {
			return status("conflict")
		}
		r.Status = "active"
	}
	return status("ok")
}
