// Package scheduler coordinates durable, explicitly leased workflow runs.
package scheduler

import (
	"encoding/json"
	"fmt"
	"strings"

	"network/wire"
)

const lastDay = 365000

type scheduler struct {
	Today      int
	Lanes      map[string]*lane
	Workers    map[string]*worker
	Runs       map[string]*run
	Jobs       map[string]*job
	Leases     map[string]*lease
	Statements map[string]statement
}

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := scheduler{
		Today:      1,
		Lanes:      make(map[string]*lane),
		Workers:    make(map[string]*worker),
		Runs:       make(map[string]*run),
		Jobs:       make(map[string]*job),
		Leases:     make(map[string]*lease),
		Statements: make(map[string]statement),
	}
	if previous != nil {
		if err := json.Unmarshal(previous, &s); err != nil {
			panic(err)
		}
	}
	reply := s.execute(c, call)
	if reply.Code != "ok" || reply.Rows != nil {
		return previous, reply
	}
	next, err := json.Marshal(&s)
	if err != nil {
		panic(err)
	}
	return next, reply
}

func (s *scheduler) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today || c.Day > lastDay {
			return result("stale")
		}
		s.Today = c.Day
		return result("ok")
	case "lane", "pause", "resume", "register", "suspend", "reinstate":
		return s.configure(c)
	case "run", "publish", "cancel", "progress", "plan":
		return s.workflow(c)
	case "task":
		return s.addTask(c)
	case "depend", "detach":
		return s.editEdge(c)
	case "job", "impact", "redrive":
		j := s.Jobs[c.ID]
		if j == nil {
			return result("missing")
		}
		if c.Op == "job" {
			return j.describe(c)
		}
		if c.Op == "impact" {
			return s.impact(s.Runs[j.Run], c.ID)
		}
		return s.redrive(j, c)
	case "next":
		best, code := s.next(c.ID)
		if code != "ok" {
			return result(code)
		}
		return row(c.ID, best.id, best.score, best.ready)
	case "claim":
		return s.claim(c)
	case "renew", "deliver", "fail", "reap", "lease":
		return s.manageLease(c, call)
	case "snapshot":
		return s.snapshot(c)
	case "history":
		return s.history(c)
	default:
		return result("unknown")
	}
}

func result(code string) wire.Result { return wire.Result{Code: code} }

func row(id string, fields ...any) wire.Result {
	values := make([]string, len(fields))
	for i, v := range fields {
		values[i] = fmt.Sprint(v)
		if values[i] == "" {
			values[i] = "-"
		}
	}
	return wire.Result{Code: "ok", Rows: map[string]string{id: strings.Join(values, ":")}}
}
