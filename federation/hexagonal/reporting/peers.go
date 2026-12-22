package reporting

import (
	"strconv"
	"strings"

	"network/group/reporting/internal/groups"
	"network/wire"
)

// Both services observe one reply per outbound operation. In particular, a
// lost signature is resolved by a later command, never by a second call.
type peers struct{ call wire.Call }

func (p peers) send(service string, c wire.Command) (map[string]string, string) {
	reply := p.call(service, c)
	switch reply.Code {
	case "ok":
		return reply.Rows, ""
	case "offline", "lost":
		return nil, "deferred"
	case "":
		return nil, "invalid"
	default:
		return nil, reply.Code
	}
}

func (p peers) read(service, op, id string, size int) ([]string, string) {
	rows, failure := p.send(service, wire.Command{Op: op, ID: id})
	if failure != "" {
		return nil, failure
	}
	fields := strings.Split(rows[id], ":")
	if len(fields) != size {
		return nil, "invalid"
	}
	return fields, ""
}

func number(value string) (int64, string) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, "invalid"
	}
	return n, ""
}

func (p peers) Unit(id string) (string, bool, string) {
	f, failure := p.read("charter", "unit", id, 4)
	if failure != "" {
		return "", false, failure
	}
	return f[0], f[3] == "active", ""
}

func (p peers) ReceivableBase(id string) (int64, string) {
	f, failure := p.read("sales", "receivable", id, 9)
	if failure != "" {
		return 0, failure
	}
	return number(f[3])
}

func (p peers) InvoiceTotal(id string) (int64, string) {
	f, failure := p.read("subscription", "invoice", id, 11)
	if failure != "" {
		return 0, failure
	}
	return number(f[5])
}

func (p peers) Principal(id string) (int64, bool, string) {
	f, failure := p.read("treasury", "wire", id, 8)
	if failure != "" {
		return 0, false, failure
	}
	amount, failure := number(f[1])
	return amount, f[7] == "final", failure
}

func (p peers) SignReport(id, mandate, unit, controller string, original int64) string {
	_, failure := p.send("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit,
		Actor: controller, Key: "recognition", Kind: "report", Amount: int(original)})
	return failure
}

func (p peers) Signed(id string) (bool, string) {
	_, failure := p.send("charter", wire.Command{Op: "receipt", ID: id, Key: "recognition"})
	if failure == "missing" {
		return false, ""
	}
	return failure == "", failure
}

func (p peers) Owner(id string) (string, string, string) {
	f, failure := p.read("recognition", "owner", id, 4)
	if failure != "" {
		return "", "", failure
	}
	return f[0], f[1], ""
}

func (p peers) Movements(cut string) (map[string]groups.Movement, string) {
	rows, failure := p.send("recognition", wire.Command{Op: "roll", ID: cut})
	if failure != "" {
		return nil, failure
	}
	if rows == nil {
		return nil, "invalid"
	}
	movements := make(map[string]groups.Movement, len(rows))
	for key, value := range rows {
		f := strings.Split(value, ":")
		if len(f) != 4 {
			return nil, "invalid"
		}
		delta, failure := number(f[3])
		if failure != "" {
			return nil, failure
		}
		movements[key] = groups.Movement{Book: f[0], Agreement: f[1], Line: f[2], Delta: delta}
	}
	return movements, ""
}

func (p peers) Origin(id string) (string, string, string) {
	f, failure := p.read("recognition", "origin", id, 6)
	if failure != "" {
		return "", "", failure
	}
	return f[1], f[2], ""
}

func (p peers) SignAudit(id, mandate, unit, officer string, count int) string {
	_, failure := p.send("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit,
		Actor: officer, Key: "consolidation", Kind: "audit", Amount: count})
	return failure
}
