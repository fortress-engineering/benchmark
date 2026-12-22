package main

import "network/wire"

type countBin struct {
	Sheet, Bin, Status          string
	First, Second, Final        int
	Recorder, Checker, Resolver string
}

func (b *countBook) zone(c wire.Command) wire.Result {
	if b.Sheets[c.Ref].Status != "counting" {
		return result("conflict")
	}
	bins := 0
	for _, v := range b.Bins {
		if v.Sheet != c.Ref {
			continue
		}
		if v.Status != "empty" {
			return result("conflict")
		}
		bins++
	}
	for _, v := range b.Bins {
		if v.Sheet == c.Ref && v.Bin == c.Key {
			return result("duplicate")
		}
	}
	if bins >= 100 {
		return result("limit")
	}
	b.Bins[c.ID] = &countBin{Sheet: c.Ref, Bin: c.Key, Status: "empty"}
	return result("ok")
}

func (b *countBook) observe(c wire.Command) wire.Result {
	v := b.Bins[c.ID]
	if v == nil {
		return result("missing")
	}
	if c.Op == "tally" {
		return row(c.ID, v.Sheet, v.Bin, v.Status, v.First, v.Second, v.Final, v.Recorder, v.Checker, v.Resolver)
	}
	state := map[string]string{"observe": "empty", "check": "blind", "resolve": "contested"}
	s := b.Sheets[v.Sheet]
	if v.Status != state[c.Op] || s.Status != "counting" {
		return result("conflict")
	}
	if c.Actor == s.Planner || c.Actor == v.Recorder || c.Actor == v.Checker {
		return result("forbidden")
	}
	if c.Units < 0 || c.Units > 1000000 {
		return result("invalid")
	}
	switch c.Op {
	case "observe":
		v.First, v.Recorder, v.Status = c.Units, c.Actor, "blind"
	case "check":
		v.Second, v.Checker, v.Status = c.Units, c.Actor, "contested"
		if v.First == v.Second {
			v.Final, v.Status = v.First, "agreed"
		}
	case "resolve":
		v.Final, v.Resolver, v.Status = c.Units, c.Actor, "resolved"
	}
	return result("ok")
}

type tally struct{ bins, remaining, contested, resolved, quantity int }

func (b *countBook) total(id string) (x tally) {
	for _, v := range b.Bins {
		if v.Sheet != id {
			continue
		}
		x.bins++
		x.quantity += v.Final
		switch v.Status {
		case "resolved":
			x.resolved++
		case "contested":
			x.contested++
			x.remaining++
		case "empty", "blind":
			x.remaining++
		}
	}
	return x
}
