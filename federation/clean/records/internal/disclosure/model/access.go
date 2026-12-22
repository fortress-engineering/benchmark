package model

import (
	"strconv"
	"strings"
)

type Request struct {
	Document, Recipient, Kind, Status string
	Expiry, Views, Used               int
}

func (r *Request) Reject(actor, custodian string) string {
	if r.Status != "requested" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	r.Status = "rejected"
	return ""
}

func (r *Request) Review(actor, custodian string, today int) string {
	if r.Status != "requested" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	if today > r.Expiry {
		return "expired"
	}
	r.Status = "reviewed"
	return ""
}

func (r *Request) CanSign(actor, custodian string, today int) string {
	if r.Status != "reviewed" {
		return "conflict"
	}
	if today > r.Expiry {
		return "expired"
	}
	if actor == r.Recipient || actor == custodian {
		return "separation"
	}
	return ""
}

func (r *Request) Revoke(actor, custodian string) string {
	if r.Status != "active" {
		return "conflict"
	}
	if actor != custodian {
		return "denied"
	}
	r.Status = "revoked"
	return ""
}

// Outstanding requests still require a disposition after their expiry date.
func (r *Request) Outstanding() bool {
	return r.Status == "requested" || r.Status == "reviewed" || r.Status == "active"
}

func (r *Request) Expire(today int) string {
	if !r.Outstanding() {
		return "conflict"
	}
	if today <= r.Expiry {
		return "early"
	}
	r.Status = "expired"
	return ""
}

type Ticket struct {
	Request string
	Day     int
}

func (r *Request) Issue(id, actor string, today int) (*Ticket, string) {
	if r.Status != "active" {
		return nil, "conflict"
	}
	if actor != r.Recipient {
		return nil, "denied"
	}
	if today > r.Expiry {
		return nil, "expired"
	}
	r.Used++
	if r.Used == r.Views {
		r.Status = "spent"
	}
	return &Ticket{Request: id, Day: today}, ""
}

func (t *Ticket) Authorize(r *Request, actor string, today int) string {
	if actor != r.Recipient {
		return "denied"
	}
	if today != t.Day {
		return "expired"
	}
	if r.Status != "active" && r.Status != "spent" {
		return "conflict"
	}
	return ""
}

type Schedule struct {
	Count int
	A, B  int64
}

// Summary reads only the retained exchange. The optional fifth field of
// protocol 2 identifies the item and has no bearing on the schedule totals.
func (d *Document) Summary() (map[string]Schedule, string) {
	totals := map[string]Schedule{}
	parts := strings.Split(d.Payload, ";")
	for _, part := range parts[1:] {
		fields := strings.Split(part, ",")
		if len(fields) != 3+d.Protocol {
			return nil, "corrupt"
		}
		a, errA := strconv.ParseInt(fields[2], 10, 64)
		b, errB := strconv.ParseInt(fields[3], 10, 64)
		if errA != nil || errB != nil || a < 0 || b < 0 || a > 1e12 || b > 1e12 {
			return nil, "corrupt"
		}
		t := totals[fields[0]]
		t.Count++
		t.A += a
		t.B += b
		totals[fields[0]] = t
	}
	return totals, ""
}
