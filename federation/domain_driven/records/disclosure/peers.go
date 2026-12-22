package disclosure

import (
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

type sources struct{ call wire.Call }

func failure(reply wire.Result) string {
	switch reply.Code {
	case "ok":
		return ""
	case "offline", "lost":
		return "deferred"
	case "":
		return "corrupt"
	default:
		return reply.Code
	}
}

func (s sources) activeUnit(site string) string {
	reply := s.call("charter", wire.Command{Op: "unit", ID: site})
	if err := failure(reply); err != "" {
		return err
	}
	fields := strings.Split(reply.Rows[site], ":")
	if len(fields) != 4 {
		return "corrupt"
	}
	if fields[3] != "active" {
		return "conflict"
	}
	return ""
}

func (s sources) authorize(id, mandate, actor, unit string, views int) string {
	return failure(s.call("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Actor: actor,
		Site: unit, Key: "disclosure", Kind: "audit", Amount: views}))
}

func (s sources) index(id string) (filingIndex, string) {
	reply := s.call("filing", wire.Command{Op: "filing", ID: id})
	if err := failure(reply); err != "" {
		return filingIndex{}, err
	}
	fields := strings.Split(reply.Rows[id], ":")
	if len(fields) != 8 {
		return filingIndex{}, "corrupt"
	}
	period, e1 := strconv.Atoi(fields[1])
	protocol, e2 := strconv.Atoi(fields[5])
	if e1 != nil || e2 != nil {
		return filingIndex{}, "corrupt"
	}
	return filingIndex{Sender: fields[0], Period: period, Status: fields[4], Protocol: protocol}, ""
}

func (s sources) payload(id string) (string, string) {
	reply := s.call("filing", wire.Command{Op: "payload", ID: id})
	return reply.Rows[id], failure(reply)
}

// Disclosure owns its interpretation of the published filing format.
// It never looks up live totals, even for superseded returns.
func (d *document) matches(payload string) bool {
	segments := strings.Split(payload, ";")
	header := strings.Split(segments[0], ",")
	if len(header) != 6 || header[0] != strconv.Itoa(d.Protocol) || header[1] != d.Sender ||
		header[3] != strconv.Itoa(d.Period) {
		return false
	}
	count, err := strconv.Atoi(header[5])
	return err == nil && count > 0 && count == len(segments)-1
}

func (d *document) summary() wire.Result {
	type total struct {
		count int
		a, b  int64
	}
	byKind := make(map[string]total)
	for _, segment := range strings.Split(d.Payload, ";")[1:] {
		fields := strings.Split(segment, ",")
		if len(fields) < 4 {
			return result("corrupt")
		}
		a, e1 := strconv.ParseInt(fields[2], 10, 64)
		b, e2 := strconv.ParseInt(fields[3], 10, 64)
		if e1 != nil || e2 != nil {
			return result("corrupt")
		}
		t := byKind[fields[0]]
		t.count++
		t.a += a
		t.b += b
		byKind[fields[0]] = t
	}
	rows := make(map[string]string)
	for kind, t := range byKind {
		rows[kind] = fmt.Sprintf("%d:%d:%d", t.count, t.a, t.b)
	}
	return wire.Result{Code: "ok", Rows: rows}
}
