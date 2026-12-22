package disclosure

import (
	"strconv"
	"strings"
)

func (d *Document) matches(payload string) bool {
	header, _, _ := strings.Cut(payload, ";")
	fields := strings.Split(header, ",")
	if len(fields) != 6 || fields[0] != strconv.Itoa(d.Protocol) || fields[1] != d.Sender || fields[3] != strconv.Itoa(d.Period) {
		return false
	}
	count, err := strconv.Atoi(fields[5])
	return err == nil && count > 0 && count == strings.Count(payload, ";")
}

type Totals struct {
	Count int
	A, B  int64
}

type Evidence struct {
	Full    string
	Summary map[string]Totals
}

// Read is repeatable within the ticket's issue day. Only View consumes quota.
func (a *Archive) Read(id, actor string) (Evidence, string) {
	t := a.Tickets[id]
	if t == nil {
		return Evidence{}, "missing"
	}
	r := a.Requests[t.Request]
	if r.Recipient != actor {
		return Evidence{}, "denied"
	}
	if t.Day != a.Today {
		return Evidence{}, "expired"
	}
	if r.Status != "active" && r.Status != "spent" {
		return Evidence{}, "conflict"
	}
	d := a.Documents[r.Document]
	if d.Status != "stored" {
		return Evidence{}, "conflict"
	}
	if r.Kind == "full" {
		return Evidence{Full: d.Payload}, ""
	}
	summary := map[string]Totals{}
	for _, segment := range strings.Split(d.Payload, ";")[1:] {
		f := strings.Split(segment, ",")
		if len(f) != 3+d.Protocol {
			return Evidence{}, "corrupt"
		}
		x, errA := strconv.ParseInt(f[2], 10, 64)
		y, errB := strconv.ParseInt(f[3], 10, 64)
		if errA != nil || errB != nil || x < 0 || y < 0 || x > 1_000_000_000_000 || y > 1_000_000_000_000 {
			return Evidence{}, "corrupt"
		}
		total := summary[f[0]]
		total.Count++
		total.A += x
		total.B += y
		summary[f[0]] = total
	}
	return Evidence{Summary: summary}, ""
}
