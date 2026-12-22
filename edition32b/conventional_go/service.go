package main

import "network/wire"

const lastServiceDay = 365_000

type serviceState struct {
	Today    int
	Policies map[string]*servicePolicy
	Devices  map[string]*device
	Recalls  map[string]*bulletin
	Tickets  map[string]*ticket
	Parts    map[string]*component
	Shifts   map[string]*shift
	Payments map[string]repairPayment
	Claims   map[string]*repairClaim
	Reports  map[string]serviceReport
}

func service(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := &serviceState{
		Today:    1,
		Policies: make(map[string]*servicePolicy),
		Devices:  make(map[string]*device),
		Recalls:  make(map[string]*bulletin),
		Tickets:  make(map[string]*ticket),
		Parts:    make(map[string]*component),
		Shifts:   make(map[string]*shift),
		Payments: make(map[string]repairPayment),
		Claims:   make(map[string]*repairClaim),
		Reports:  make(map[string]serviceReport),
	}
	restore(previous, s)
	return commit(previous, s, s.execute(c, call))
}

func (s *serviceState) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today {
			return result("stale")
		}
		if c.Day > lastServiceDay {
			return result("invalid")
		}
		s.Today = c.Day
		return result("ok")
	case "policy", "retire":
		return s.policy(c)
	case "enroll":
		return s.enroll(c, call)
	case "device", "transfer", "retiredevice":
		return s.handleDevice(c)
	case "recall", "lift", "bulletin":
		return s.bulletin(c)
	case "ticket":
		return s.openTicket(c, call)
	case "diagnose", "cancel", "case", "estimate", "consent":
		return s.intake(c)
	case "part":
		return s.quotePart(c)
	case "remove", "reserve", "install", "component":
		return s.component(c, call)
	case "bench", "capacity":
		return s.bench(c)
	case "schedule", "reschedule":
		return s.schedule(c)
	case "complete":
		return s.complete(c)
	case "payment":
		return s.collectPayment(c)
	case "release", "close":
		return s.delivery(c, call)
	case "invoice":
		return s.invoice(c.ID)
	case "file":
		return s.fileClaim(c)
	case "assess", "appeal", "decide", "accept", "claim":
		return s.handleClaim(c)
	case "snapshot":
		return s.snapshot(c)
	case "report":
		r, ok := s.Reports[c.ID]
		if !ok {
			return result("missing")
		}
		return r.details(c.ID, c.Version)
	default:
		return result("unknown")
	}
}
