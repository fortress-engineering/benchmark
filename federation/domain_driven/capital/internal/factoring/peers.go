package factoring

import (
	"network/wire"
	"strconv"
	"strings"
)

// The lending context consumes only facts needed for underwriting and
// settlement. External projection offsets and status names stop here.
type peers struct{ call wire.Call }

func (p peers) request(service string, c wire.Command) (wire.Result, string) {
	r := p.call(service, c)
	switch r.Code {
	case "ok":
		return r, ""
	case "offline", "lost":
		return r, "deferred"
	default:
		return r, r.Code
	}
}

func (p peers) read(service, op, id string, n int) ([]string, string) {
	r, code := p.request(service, wire.Command{Op: op, ID: id})
	if code != "" {
		return nil, code
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != n {
		return nil, "mismatch"
	}
	return fields, ""
}

func (p peers) activeCompany(unit string) (string, string) {
	v, code := p.read("charter", "unit", unit, 4)
	if code != "" {
		return "", code
	}
	if v[3] != "active" {
		return "", "conflict"
	}
	return v[0], ""
}

func (p peers) invoice(id string) (receivable, string) {
	v, code := p.read("sales", "receivable", id, 9)
	if code != "" {
		return receivable{}, code
	}
	base, e1 := strconv.ParseInt(v[3], 10, 64)
	paid, e2 := strconv.ParseInt(v[6], 10, 64)
	due, e3 := strconv.Atoi(v[4])
	if e1 != nil || e2 != nil || e3 != nil {
		return receivable{}, "mismatch"
	}
	return receivable{Buyer: v[1], Base: base, Paid: paid, Due: due, Open: v[8] == "open"}, ""
}

func (p peers) finalCash(id string) (int64, string) {
	v, code := p.read("treasury", "wire", id, 8)
	if code != "" {
		return 0, code
	}
	if v[7] != "final" {
		return 0, "waiting"
	}
	cash, err := strconv.ParseInt(v[1], 10, 64)
	if err != nil {
		return 0, "mismatch"
	}
	return cash, ""
}

func (p peers) mandate(c wire.Command) authorizeRelease {
	return func(unit string) string {
		_, code := p.request("charter", wire.Command{Op: "sign", ID: c.ID, Actor: c.Actor, Ref: c.Ref, Site: unit, Key: "factor", Kind: "release", Amount: c.Amount})
		return code
	}
}
