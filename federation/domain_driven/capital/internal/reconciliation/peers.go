package reconciliation

import (
	"network/wire"
	"strconv"
	"strings"
)

// Translate operational receipts into the distribution wire and the
// amount originally posted. No downstream balance is authoritative here.
type sources struct{ call wire.Call }

func (s sources) request(service string, c wire.Command) (wire.Result, string) {
	r := s.call(service, c)
	switch r.Code {
	case "ok":
		return r, ""
	case "lost", "offline":
		return r, "deferred"
	default:
		return r, r.Code
	}
}

func (s sources) read(service, op, id string, size int) ([]string, string) {
	r, code := s.request(service, wire.Command{Op: op, ID: id})
	if code != "" {
		return nil, code
	}
	v := strings.Split(r.Rows[id], ":")
	if len(v) != size {
		return nil, "mismatch"
	}
	return v, ""
}

func (s sources) finalSettlement(id string) (settlement, string) {
	v, code := s.read("treasury", "wire", id, 8)
	if code != "" {
		return settlement{}, code
	}
	if v[7] != "final" {
		return settlement{}, "waiting"
	}
	amount, err := strconv.ParseInt(v[1], 10, 64)
	if err != nil {
		return settlement{}, "mismatch"
	}
	return settlement{Facility: v[0], Maker: v[4], Principal: amount}, ""
}

func receipt(wireID, amount string) (posting, string) {
	value, err := strconv.ParseInt(amount, 10, 64)
	if err != nil || wireID == "-" {
		return posting{}, "mismatch"
	}
	return posting{Wire: wireID, Amount: value}, ""
}

func (s sources) posting(kind, key string) (posting, string) {
	switch kind {
	case "payroll":
		v, code := s.read("payroll", "payment", key, 5)
		if code != "" {
			return posting{}, code
		}
		if v[3] != "paid" {
			return posting{}, "waiting"
		}
		return receipt(v[4], v[2])
	case "duty":
		v, code := s.read("customs", "payment", key, 4)
		if code != "" {
			return posting{}, code
		}
		return receipt(v[1], v[2])
	case "advance":
		v, code := s.read("factor", "loan", key, 13)
		if code != "" {
			return posting{}, code
		}
		if v[11] == "-" {
			return posting{}, "waiting"
		}
		return receipt(v[11], v[10])
	case "recourse":
		v, code := s.read("factor", "recovery", key, 7)
		if code != "" {
			return posting{}, code
		}
		return receipt(v[2], v[3])
	}
	return posting{}, "invalid"
}

func (s sources) audit(c wire.Command) authorizeAudit {
	return func(count int) string {
		_, code := s.request("charter", wire.Command{Op: "sign", ID: c.ID, Actor: c.Actor, Ref: c.Ref, Site: c.Site, Key: "control", Kind: "audit", Amount: count})
		return code
	}
}
