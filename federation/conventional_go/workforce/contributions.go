package workforce

import (
	"fmt"
	"strings"

	"network/wire"
)

type contribution struct {
	Run, Shift, Identity, Flags, Status string
	Start, End, Hours                   int
	Wage                                int64
}

func (p *payroll) collect(c wire.Command, call wire.Call) wire.Result {
	if p.Contributions[c.ID] != nil {
		return result("duplicate")
	}
	r := p.Runs[c.Ref]
	if r == nil {
		return result("missing")
	}
	if r.Status != "collecting" {
		return result("conflict")
	}
	for _, item := range p.Contributions {
		if item.Run == c.Ref && item.Shift == c.Key && item.Status == "included" {
			return result("duplicate")
		}
	}
	reply := contact(call, "roster", wire.Command{Op: "record", ID: c.Key})
	if reply.Code != "ok" {
		return reply
	}
	record := fields(reply, c.Key, 10)
	if record[3] != r.Company {
		return result("mismatch")
	}
	actual := number(record[5])
	weekStart := 1 + (r.Week-1)*168
	start, end := max(weekStart, actual), min(weekStart+168, number(record[6]))
	if start >= end {
		return result("outside")
	}
	identity := record[4]
	prof := p.Profiles[identity]
	if prof == nil {
		return result("missing")
	}
	if prof.Worker != record[0] {
		return result("mismatch")
	}

	p.Contributions[c.ID] = &contribution{
		Run: c.Ref, Shift: c.Key, Identity: identity, Start: start, End: end,
		Wage: int64(number(record[7])), Hours: number(record[8]),
		Flags: record[9][start-actual : end-actual], Status: "included",
	}
	return result("ok")
}

func (p *payroll) verify(c wire.Command, r *run, call wire.Call) wire.Result {
	prof := p.Profiles[c.Ref]
	if prof == nil {
		return result("missing")
	}
	reply := contact(call, "roster", wire.Command{Op: "week", ID: prof.Worker, Day: r.Week})
	if reply.Code != "ok" {
		return reply
	}
	matched, unexpected, different := 0, 0, 0
	for _, item := range p.Contributions {
		if item.Run != c.ID || item.Identity != c.Ref || item.Status != "included" {
			continue
		}
		expected, exists := reply.Rows[item.Shift]
		switch {
		case !exists:
			unexpected++
		case expected == fmt.Sprintf("%d:%d", item.End-item.Start, strings.Count(item.Flags, "1")):
			matched++
		default:
			different++
		}
	}
	absent := len(reply.Rows) - matched - different
	return row(c.ID, "%d:%d:%d:%d", matched, absent, unexpected, different)
}
