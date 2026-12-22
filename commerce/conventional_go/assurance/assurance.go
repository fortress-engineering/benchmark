// Package assurance manages containment, outreach and customer relief
// against the production scope observed when an incident was reported.
package assurance

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

const lastDay = 365000

type state struct {
	Today     int
	Incidents map[string]*incident
	Holds     map[string]*hold
	Alerts    map[string]*alert
	Notices   map[string]*notice
	Grants    map[string]*grant
	Audits    map[string]audit
}

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := state{
		Today:     1,
		Incidents: make(map[string]*incident),
		Holds:     make(map[string]*hold),
		Alerts:    make(map[string]*alert),
		Notices:   make(map[string]*notice),
		Grants:    make(map[string]*grant),
		Audits:    make(map[string]audit),
	}
	if previous != nil {
		if err := json.Unmarshal(previous, &s); err != nil {
			panic(err)
		}
	}
	r := s.execute(c, call)
	if r.Code != "ok" || r.Rows != nil {
		return previous, r
	}
	next, err := json.Marshal(&s)
	if err != nil {
		panic(err)
	}
	return next, r
}

func (s *state) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today || c.Day > lastDay {
			return result("stale")
		}
		s.Today = c.Day
		return result("ok")
	case "incident":
		return s.investigate(c, call)
	case "scope", "case", "authorize", "dismiss", "compliance", "cost", "close":
		i := s.Incidents[c.ID]
		if i == nil {
			return result("missing")
		}
		return s.manage(i, c)
	case "hold":
		return s.requestHold(c)
	case "isolate", "grade", "dispose", "custody":
		return s.custody(c, call)
	case "alert":
		return s.publish(c, call)
	case "notice":
		return s.propose(c, call)
	case "screen", "identify", "acknowledge", "verify", "noticeview", "escalate":
		return s.outreach(c, call)
	case "relief":
		return s.relief(c)
	case "approve", "issue", "settle", "grant":
		return s.payment(c, call)
	case "audit", "evidence":
		return s.report(c)
	default:
		return result("unknown")
	}
}

func result(code string) wire.Result { return wire.Result{Code: code} }

func row(id string, fields ...any) wire.Result {
	parts := make([]string, len(fields))
	for i, v := range fields {
		parts[i] = fmt.Sprint(v)
		if parts[i] == "" {
			parts[i] = "-"
		}
	}
	return wire.Result{Code: "ok", Rows: map[string]string{id: strings.Join(parts, ":")}}
}

func contact(call wire.Call, service string, c wire.Command) wire.Result {
	r := call(service, c)
	if r.Code == "offline" || r.Code == "lost" {
		return result("deferred")
	}
	return r
}

// All peer observations use current, full projections regardless of
// which version a caller later requests from assurance.
func read(call wire.Call, service, op, id string, width int) ([]string, string) {
	r := contact(call, service, wire.Command{Op: op, ID: id})
	if r.Code != "ok" {
		return nil, r.Code
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != width {
		return nil, "disputed"
	}
	return fields, "ok"
}

func number(field string) int {
	n, err := strconv.Atoi(field)
	if err != nil {
		panic(err)
	}
	return n
}
