package scheduler

import (
	"strings"

	"network/wire"
)

type run struct {
	Lane, Owner, Status string
	Jobs                []string
}

type job struct {
	Run, Kind, Key, Status string
	Priority, Ready        int
	Requires               []string
	Attempts, Redrives     int
	Lease, LastWorker      string
}

func (s *scheduler) workflow(c wire.Command) wire.Result {
	r := s.Runs[c.ID]
	if c.Op == "run" {
		if r != nil {
			return result("duplicate")
		}
		if s.Lanes[c.Ref] == nil {
			return result("missing")
		}
		s.Runs[c.ID] = &run{Lane: c.Ref, Owner: c.Actor, Status: "draft"}
		return result("ok")
	}
	if r == nil {
		return result("missing")
	}
	switch c.Op {
	case "plan":
		return s.plan(r)
	case "progress":
		if c.Version == 1 {
			return row(c.ID, r.Lane, r.Owner, r.Status)
		}
		counts := map[string]int{}
		for _, id := range r.Jobs {
			counts[s.Jobs[id].Status]++
		}
		return row(c.ID, r.Lane, r.Owner, r.Status, counts["waiting"], counts["leased"], counts["dead"], counts["succeeded"], counts["cancelled"])
	}
	if r.Status != "draft" && !(c.Op == "cancel" && r.Status == "active") {
		return result("conflict")
	}
	if r.Owner != c.Actor {
		return result("forbidden")
	}
	if c.Op == "publish" {
		if len(r.Jobs) == 0 {
			return result("empty")
		}
		r.Status = "active"
		return result("ok")
	}
	for _, id := range r.Jobs {
		if s.Jobs[id].Status == "leased" {
			return result("busy")
		}
	}
	for _, id := range r.Jobs {
		if j := s.Jobs[id]; j.Status != "succeeded" {
			j.Status = "cancelled"
		}
	}
	r.Status = "cancelled"
	return result("ok")
}

func (s *scheduler) addTask(c wire.Command) wire.Result {
	if s.Jobs[c.ID] != nil {
		return result("duplicate")
	}
	r := s.Runs[c.Ref]
	if r == nil {
		return result("missing")
	}
	if r.Status != "draft" {
		return result("conflict")
	}
	if _, ok := actions[c.Kind]; !ok || c.Amount < 1 || c.Amount > 100 || c.Day < s.Today || c.Day > lastDay {
		return result("invalid")
	}
	for _, id := range r.Jobs {
		j := s.Jobs[id]
		if j.Kind == c.Kind && j.Key == c.Key {
			return result("duplicate")
		}
	}
	if len(r.Jobs) >= s.Lanes[r.Lane].Capacity {
		return result("limit")
	}
	s.Jobs[c.ID] = &job{Run: c.Ref, Kind: c.Kind, Key: c.Key, Priority: c.Amount, Ready: c.Day, Status: "waiting"}
	r.Jobs = append(r.Jobs, c.ID)
	return result("ok")
}

func (j *job) describe(c wire.Command) wire.Result {
	key := j.Key
	if j.Kind == "payment" && strings.HasPrefix(key, "P:") {
		key = "P~" + key[2:]
	}
	if c.Version == 1 {
		return row(c.ID, j.Run, j.Kind, key, j.Status)
	}
	return row(c.ID, j.Run, j.Kind, key, j.Status, j.Ready, j.Attempts, j.Redrives, j.Lease)
}
