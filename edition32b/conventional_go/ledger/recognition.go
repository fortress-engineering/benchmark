package ledger

import (
	"strconv"
	"strings"

	"network/wire"
)

type recognition struct {
	Kind, Ref string
	Value     int
}

func (s recognition) row(id string) wire.Result {
	return row(id, s.Kind, strings.Replace(s.Ref, "P:", "P~", 1), s.Value)
}

// The peer authority and reference identify a fact. In particular, both
// transfer kinds occupy the same merchant payment namespace.
func peer(kind string) (service, op string) {
	switch kind {
	case "build":
		return "plant", "entry"
	case "sale":
		return "sales", "receivable"
	case "service":
		return "service", "invoice"
	case "payout", "refund":
		return "merchant", "payment"
	default:
		return "", ""
	}
}

func (b *books) attach(j *journal, c wire.Command, call wire.Call) wire.Result {
	if j.Status != "submitted" || j.Reason != "ordinary" || j.Source.Kind != "" {
		return result("conflict")
	}
	service, op := peer(c.Kind)
	if service == "" {
		return result("invalid")
	}
	for _, other := range b.Journals {
		if other.Source.Ref == c.Ref {
			owner, _ := peer(other.Source.Kind)
			if owner == service {
				return result("duplicate")
			}
		}
	}
	reply := call(service, wire.Command{Op: op, ID: c.Ref})
	switch reply.Code {
	case "offline", "lost":
		return result("deferred")
	case "ok":
	default:
		return reply
	}
	value, code := recognizedValue(c.Kind, reply.Rows[c.Ref])
	if code != "" {
		return result(code)
	}
	debits := 0
	for _, total := range b.preview(j) {
		if total > 0 {
			debits += total
		}
	}
	if value != debits {
		return result("mismatch")
	}
	j.Source = recognition{Kind: c.Kind, Ref: c.Ref, Value: value}
	return result("ok")
}

func recognizedValue(kind, projection string) (int, string) {
	fields := strings.Split(projection, ":")
	var amount string
	switch kind {
	case "build":
		if len(fields) != 7 {
			return 0, "mismatch"
		}
		materials, err1 := strconv.Atoi(fields[5])
		labor, err2 := strconv.Atoi(fields[6])
		if err1 != nil || err2 != nil {
			return 0, "mismatch"
		}
		return materials + labor, ""
	case "sale":
		if len(fields) != 9 {
			return 0, "mismatch"
		}
		amount = fields[3]
	case "service":
		if len(fields) != 6 {
			return 0, "mismatch"
		}
		amount = fields[0]
	case "payout", "refund":
		if len(fields) != 9 || fields[0] != kind {
			return 0, "mismatch"
		}
		if fields[4] != "settled" && fields[4] != "reversed" {
			return 0, "waiting"
		}
		amount = fields[2]
	}
	value, err := strconv.Atoi(amount)
	if err != nil {
		return 0, "mismatch"
	}
	return value, ""
}
