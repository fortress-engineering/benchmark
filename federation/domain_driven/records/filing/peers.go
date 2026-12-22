package filing

import (
	"strconv"
	"strings"

	"network/wire"
)

type exchange struct{ call wire.Call }

func failed(r wire.Result) string {
	switch r.Code {
	case "offline", "lost":
		return "deferred"
	case "ok":
		return ""
	case "":
		return "corrupt"
	default:
		return r.Code
	}
}

func (x exchange) fields(service, op, id string, width int) ([]string, string) {
	response := x.call(service, wire.Command{Op: op, ID: id})
	if err := failed(response); err != "" {
		return nil, err
	}
	row := strings.Split(response.Rows[id], ":")
	if len(row) != width {
		return nil, "corrupt"
	}
	return row, ""
}

func (x exchange) company(unit string) (string, string) {
	row, err := x.fields("charter", "unit", unit, 4)
	if err != "" {
		return "", err
	}
	if row[3] != "active" {
		return "", "conflict"
	}
	return row[0], ""
}

func (x exchange) authorize(id, mandate, actor, unit string, count int) string {
	return failed(x.call("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Actor: actor, Site: unit,
		Key: "filing", Kind: "report", Amount: count}))
}

func (x exchange) deliver(id, sender string, serial, protocol int, payload string) string {
	return failed(x.call("bureau", wire.Command{Op: "receive", ID: id, Ref: sender,
		Amount: serial, Version: protocol, SKU: payload}))
}

func (x exchange) status(id string) (decision, string) {
	row, err := x.fields("bureau", "status", id, 2)
	if err != "" {
		return decision{}, err
	}
	return decision{State: row[0], Reason: row[1]}, ""
}

// Translate each upstream projection into the evidence the return needs.
// The two schedule columns have different meanings in each projection.
func (x exchange) observe(kind, key string) (observation, string) {
	var fact observation
	var invalid bool
	value := func(s string) int64 {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			invalid = true
		}
		return n
	}
	switch kind {
	case "wages":
		row, err := x.fields("payroll", "summary", key, 8)
		if err != "" {
			return fact, err
		}
		fact = observation{Company: row[0], Period: int(value(row[1])), Final: row[3] == "closed",
			A: value(row[5]), B: value(row[6])}
	case "imports":
		row, err := x.fields("customs", "declaration", key, 9)
		if err != "" {
			return fact, err
		}
		duty, vat := value(row[5]), value(row[6])
		fact = observation{Final: row[3] == "closed", A: duty + vat, B: value(row[8])}
	case "clearing":
		row, err := x.fields("control", "register", key, 6)
		if err != "" {
			return fact, err
		}
		fact = observation{Period: int(value(row[0])), Final: row[5] == "sealed", A: value(row[4]), B: value(row[3])}
	case "credit":
		row, err := x.fields("factor", "exposure", key, 5)
		if err != "" {
			return fact, err
		}
		fact = observation{Final: value(row[0]) == 0 && value(row[1]) == 0, A: value(row[2]), B: value(row[4])}
	}
	if invalid {
		return observation{}, "corrupt"
	}
	return fact, ""
}
