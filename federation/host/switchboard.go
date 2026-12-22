package main

import (
	"encoding/json"
	"fmt"
	"network/wire"
	"os"
)

type posting struct {
	Source, Target, Channel string
	Principal, Toll         int
}

type obligation struct {
	posting
	State string
}

func (v obligation) line() string {
	return fmt.Sprintf("%s:%s:%s:%d:%d:%s", v.Source, v.Target, v.Channel, v.Principal, v.Toll, v.State)
}

type register struct {
	Holds   map[string]bool
	Entries map[string]obligation
}

// Standby deployments can reconstruct the register from an append-only
// feed. Keep the configured back end fixed for the life of each directory.
type change struct {
	Key         string
	Instruction string
	Payment     obligation
}

func (r register) apply(e change) {
	switch e.Instruction {
	case "lift":
		delete(r.Holds, e.Key)
	case "embargo":
		r.Holds[e.Key] = true
	case "commit", "reverse":
		r.Entries[e.Key] = e.Payment
	default:
		panic("bad clearing feed")
	}
}

func switchboard(previous []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
	var log []change
	r := register{map[string]bool{}, map[string]obligation{}}
	journal := os.Getenv("GROUP_CLEARING") == "journal"
	if len(previous) != 0 {
		if journal {
			if err := json.Unmarshal(previous, &log); err != nil {
				panic(err)
			}
			for _, e := range log {
				r.apply(e)
			}
		} else if err := json.Unmarshal(previous, &r); err != nil {
			panic(err)
		}
	}
	reply := func(code string) ([]byte, wire.Result) { return previous, wire.Result{Code: code} }
	v, found := r.Entries[c.ID]
	code := "ok"
	switch c.Op {
	case "statement", "record":
		rows := map[string]string{}
		if c.Op == "record" {
			if !found {
				return reply("missing")
			}
			rows[c.ID] = v.line()
		} else {
			for id, row := range r.Entries {
				rows[id] = row.line()
			}
		}
		return previous, wire.Result{Code: "ok", Rows: rows}
	case "embargo", "lift":
		if r.Holds[c.ID] == (c.Op == "embargo") {
			return reply("conflict")
		}
	case "commit", "reverse", "find":
		p := posting{c.Ref, c.Key, c.Kind, c.Amount, c.Tax}
		if found && v.posting != p {
			return reply("disputed")
		}
		switch {
		case c.Op == "reverse":
			if !found {
				return reply("missing")
			}
			if v.State == "rejected" {
				return reply("conflict")
			}
			if v.State == "reversed" {
				return reply("ok")
			}
			v.State = "reversed"
		case found:
			if v.State == "reversed" {
				return reply("conflict")
			}
			if v.State == "rejected" {
				return reply("rejected")
			}
			return reply("ok")
		case c.Op == "find":
			return reply("unmatched")
		default:
			v = obligation{p, "committed"}
			if r.Holds[p.Channel] {
				v.State = "rejected"
				code = "rejected"
			}
		}
	default:
		return reply("unknown")
	}
	event := change{c.ID, c.Op, v}
	var out any
	if journal {
		out = append(log, event)
	} else {
		r.apply(event)
		out = r
	}
	next, err := json.Marshal(out)
	if err != nil {
		panic(err)
	}
	return next, wire.Result{Code: code}
}
