package adapter

import (
	"strconv"
	"strings"

	"network/internal/domain"
	"network/wire"
)

func (g gateway) Fact(kind, ref string) (domain.SourceFact, domain.Fault) {
	var fact domain.SourceFact
	var service, op string
	var size, index int
	switch kind {
	case "build":
		service, op, size, index = "plant", "entry", 7, 5
	case "sale":
		service, op, size, index = "sales", "receivable", 9, 3
	case "service":
		service, op, size, index = "service", "invoice", 6, 0
	case "payout", "refund":
		service, op, size, index = "merchant", "payment", 9, 2
	default:
		return fact, domain.Invalid
	}
	rows, f := g.request(service, wire.Command{Op: op, ID: ref})
	if f != "" {
		return fact, f
	}
	fields := strings.Split(rows[ref], ":")
	if len(fields) != size {
		return fact, domain.Disputed
	}
	amount, err := strconv.Atoi(fields[index])
	if err != nil {
		return fact, domain.Disputed
	}
	fact.Amount = amount
	switch kind {
	case "build":
		labor, err := strconv.Atoi(fields[6])
		if err != nil {
			return fact, domain.Disputed
		}
		fact.Amount += labor
	case "payout", "refund":
		fact.Kind, fact.Status = fields[0], fields[4]
	}
	return fact, ""
}
