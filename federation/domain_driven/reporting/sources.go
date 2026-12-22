package reporting

import (
	"strconv"
	"strings"

	"network/wire"
)

// Translate protocol failures at the edge. No adapter retries a contact.
func contact(call wire.Call, to string, c wire.Command) (map[string]string, string) {
	result := call(to, c)
	switch result.Code {
	case "offline", "lost":
		return nil, "deferred"
	case "ok":
		return result.Rows, ""
	default:
		return nil, result.Code
	}
}

func columns(row string, width int) []string {
	cols := strings.Split(row, ":")
	if len(cols) != width {
		panic("malformed peer row")
	}
	return cols
}

func cents(value string) int64 {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		panic("malformed monetary value")
	}
	return n
}

type revenueSources struct{ call wire.Call }

func (s revenueSources) activeCompany(unit string) (string, string) {
	rows, err := contact(s.call, "charter", wire.Command{Op: "unit", ID: unit})
	if err != "" {
		return "", err
	}
	branch := columns(rows[unit], 4)
	if branch[3] != "active" {
		return "", "conflict"
	}
	return branch[0], ""
}

func (s revenueSources) valuation(kind, key string) (int64, string) {
	var service, op string
	var width, price int
	switch kind {
	case "trade":
		service, op, width, price = "sales", "receivable", 9, 3
	case "term":
		service, op, width, price = "subscription", "invoice", 11, 5
	case "transfer":
		service, op, width, price = "treasury", "wire", 8, 1
	default:
		return 0, "invalid"
	}
	rows, err := contact(s.call, service, wire.Command{Op: op, ID: key})
	if err != "" {
		return 0, err
	}
	record := columns(rows[key], width)
	if kind == "transfer" && record[7] != "final" {
		return 0, "waiting"
	}
	return cents(record[price]), ""
}

func (s revenueSources) authorize(id, mandate, unit, actor string, original int64) string {
	_, err := contact(s.call, "charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: actor, Key: "recognition", Kind: "report", Amount: int(original)})
	return err
}

func (s revenueSources) requireUnsigned(id string) string {
	_, err := contact(s.call, "charter", wire.Command{Op: "receipt", ID: id, Key: "recognition"})
	switch err {
	case "missing":
		return ""
	case "":
		return "signed"
	default:
		return err
	}
}

// Consolidation imports immutable facts. It has no references to the revenue
// ledger's aggregates or pricing schema, even when both run in one process.
type groupSources struct{ call wire.Call }

func (s groupSources) owner(book string) (bookIdentity, string) {
	rows, err := contact(s.call, "recognition", wire.Command{Op: "owner", ID: book})
	if err != "" {
		return bookIdentity{}, err
	}
	owner := columns(rows[book], 4)
	return bookIdentity{Book: book, Unit: owner[0], Company: owner[1]}, ""
}

func (s groupSources) movements(cut string) (map[string]reportedMovement, string) {
	rows, err := contact(s.call, "recognition", wire.Command{Op: "roll", ID: cut})
	if err != "" {
		return nil, err
	}
	moves := make(map[string]reportedMovement, len(rows))
	for id, value := range rows {
		entry := columns(value, 4)
		moves[id] = reportedMovement{Book: entry[0], Agreement: entry[1], Line: entry[2], Delta: cents(entry[3])}
	}
	return moves, ""
}

func (s groupSources) origin(agreement string) (classification, string) {
	rows, err := contact(s.call, "recognition", wire.Command{Op: "origin", ID: agreement})
	if err != "" {
		return classification{}, err
	}
	source := columns(rows[agreement], 6)
	kind := "external"
	if source[1] == "transfer" {
		kind = "internal"
	}
	return classification{Status: kind, Source: source[2]}, ""
}

func (s groupSources) certify(id, mandate, unit, actor string, count int) string {
	_, err := contact(s.call, "charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: actor, Key: "consolidation", Kind: "audit", Amount: max(1, count)})
	return err
}
