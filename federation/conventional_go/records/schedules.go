package records

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"network/wire"
)

type item struct {
	ID, Return, Kind, Key, Status string
	A, B                          int64
}

type source struct {
	service, op string
	width       int
}

func (r *registry) include(c wire.Command, call wire.Call) wire.Result {
	if r.Items[c.ID] != nil {
		return result("duplicate")
	}
	f := r.Returns[c.Ref]
	if f == nil {
		return result("missing")
	}
	if f.Status != "draft" {
		return result("conflict")
	}
	var src source
	switch c.Kind {
	case "wages":
		src = source{"payroll", "summary", 8}
	case "imports":
		src = source{"customs", "declaration", 9}
	case "clearing":
		src = source{"control", "register", 6}
	case "credit":
		src = source{"factor", "exposure", 5}
	default:
		return result("invalid")
	}
	for _, i := range r.Items {
		if i.Return == c.Ref && i.Status == "included" && i.Kind == c.Kind && i.Key == c.Key {
			return result("duplicate")
		}
	}
	fields, reply := lookup(call, src.service, src.op, c.Key, src.width)
	if reply.Code != "ok" {
		return reply
	}
	i := &item{ID: c.ID, Return: c.Ref, Kind: c.Kind, Key: c.Key, Status: "included"}
	if code := i.verify(fields, r.Senders[f.Sender].Company, f.Period); code != "ok" {
		return result(code)
	}
	if f.Protocol == 1 && (i.A > 999999999 || i.B > 999999999 || i.Kind == "credit") {
		return result("upgrade")
	}
	r.Items[c.ID] = i
	return result("ok")
}

// verify extracts only the quantities belonging to this schedule. Source
// projections use canonical, unpadded decimal for periods and balances.
func (i *item) verify(fields []string, company string, period int) string {
	var a, b string
	switch i.Kind {
	case "wages":
		if fields[3] != "closed" {
			return "waiting"
		}
		if fields[0] != company || fields[1] != strconv.Itoa(period) {
			return "mismatch"
		}
		a, b = fields[5], fields[6]
	case "imports":
		if fields[3] != "closed" {
			return "waiting"
		}
		a, b = fields[5], fields[8]
	case "clearing":
		if fields[5] != "sealed" {
			return "waiting"
		}
		if fields[0] != strconv.Itoa(period) {
			return "mismatch"
		}
		a, b = fields[4], fields[3]
	case "credit":
		if fields[0] != "0" || fields[1] != "0" {
			return "waiting"
		}
		a, b = fields[2], fields[4]
	}
	const maxValue = 1_000_000_000_000
	var err error
	i.A, err = strconv.ParseInt(a, 10, 64)
	if err != nil || i.A < 0 || i.A > maxValue {
		return "invalid"
	}
	if i.Kind == "imports" {
		vat, err := strconv.ParseInt(fields[6], 10, 64)
		if err != nil || vat < 0 || vat > maxValue-i.A {
			return "invalid"
		}
		i.A += vat
	}
	i.B, err = strconv.ParseInt(b, 10, 64)
	if err != nil || i.B < 0 || i.B > maxValue {
		return "invalid"
	}
	return "ok"
}

func (r *registry) submit(id string, f *report) wire.Result {
	if f.Status != "draft" {
		return result("conflict")
	}
	var items []*item
	for _, i := range r.Items {
		if i.Return == id && i.Status == "included" {
			items = append(items, i)
		}
	}
	if len(items) == 0 {
		return result("empty")
	}
	if len(items) > 64 {
		return result("limit")
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind != items[j].Kind {
			return items[i].Kind < items[j].Kind
		}
		return items[i].Key < items[j].Key
	})

	s := r.Senders[f.Sender]
	s.LastSerial++
	f.Serial, f.Count = s.LastSerial, len(items)
	var payload strings.Builder
	fmt.Fprintf(&payload, "%d,%s,%d,%d,%s,%d", f.Protocol, f.Sender, f.Serial, f.Period, f.Parent, f.Count)
	for _, i := range items {
		fmt.Fprintf(&payload, ";%s,%s,%d,%d", i.Kind, i.Key, i.A, i.B)
		if f.Protocol == 2 {
			payload.WriteByte(',')
			payload.WriteString(i.ID)
		}
	}
	f.Payload, f.Status = payload.String(), "submitted"
	return result("ok")
}

type amounts struct {
	Count int
	A, B  int64
}
type schedules map[string]amounts

func (s schedules) add(kind string, a, b int64) {
	v := s[kind]
	v.Count++
	v.A += a
	v.B += b
	s[kind] = v
}

func (r *registry) totals(id string) schedules {
	s := make(schedules)
	for _, i := range r.Items {
		if i.Return == id && i.Status == "included" {
			s.add(i.Kind, i.A, i.B)
		}
	}
	return s
}

func (s schedules) rows() wire.Result {
	values := make(map[string]string)
	for kind, v := range s {
		values[kind] = fmt.Sprintf("%d:%d:%d", v.Count, v.A, v.B)
	}
	return rows(values)
}

func (s schedules) delta(prior schedules) wire.Result {
	values := make(map[string]string)
	for kind, v := range s {
		old := prior[kind]
		values[kind] = fmt.Sprintf("%d:%d", v.A-old.A, v.B-old.B)
	}
	for kind, old := range prior {
		if _, found := s[kind]; !found {
			values[kind] = fmt.Sprintf("%d:%d", -old.A, -old.B)
		}
	}
	return rows(values)
}
