package reporting

import (
	"strconv"
	"strings"

	"network/group/reporting/domain"
	"network/group/reporting/usecase"
	"network/wire"
)

type peers struct{ call wire.Call }

func (p peers) request(service string, c wire.Command) (map[string]string, domain.Failure) {
	reply := p.call(service, c)
	switch reply.Code {
	case "ok":
		return reply.Rows, ""
	case "offline", "lost":
		return nil, "deferred"
	case "":
		return nil, "mismatch"
	default:
		return nil, domain.Failure(reply.Code)
	}
}

func (p peers) read(service, op, id string, count int) ([]string, domain.Failure) {
	rows, err := p.request(service, wire.Command{Op: op, ID: id})
	if err != "" {
		return nil, err
	}
	fields := strings.Split(rows[id], ":")
	if len(rows) != 1 || len(fields) != count {
		return nil, "mismatch"
	}
	return fields, ""
}

func (p peers) Unit(id string) (string, string, domain.Failure) {
	f, err := p.read("charter", "unit", id, 4)
	if err != "" {
		return "", "", err
	}
	return f[0], f[3], ""
}

func (p peers) Owner(book string) (string, string, domain.Failure) {
	f, err := p.read("recognition", "owner", book, 4)
	if err != "" {
		return "", "", err
	}
	return f[0], f[1], ""
}

func (p peers) Sign(s usecase.Signature) domain.Failure {
	_, err := p.request("charter", wire.Command{Op: "sign", ID: s.ID, Ref: s.Mandate, Site: s.Unit,
		Actor: s.Actor, Key: s.Consumer, Kind: s.Role, Amount: s.Amount})
	return err
}

func (p peers) Receipt(id, consumer string) domain.Failure {
	_, err := p.request("charter", wire.Command{Op: "receipt", ID: id, Key: consumer})
	return err
}

func (p peers) Valuation(source domain.Source) (int, string, domain.Failure) {
	var service, op string
	var size, index int
	switch source.Kind {
	case "trade":
		service, op, size, index = "sales", "receivable", 9, 3
	case "term":
		service, op, size, index = "subscription", "invoice", 11, 5
	case "transfer":
		service, op, size, index = "treasury", "wire", 8, 1
	default:
		return 0, "", domain.Invalid
	}
	f, err := p.read(service, op, source.Key, size)
	if err != "" {
		return 0, "", err
	}

	amount, parseErr := strconv.Atoi(f[index])
	if parseErr != nil {
		return 0, "", domain.Invalid
	}
	return amount, f[size-1], ""
}

func (p peers) Roll(cut string) (map[string]domain.RollItem, domain.Failure) {
	rows, err := p.request("recognition", wire.Command{Op: "roll", ID: cut})
	if err != "" {
		return nil, err
	}
	items := make(map[string]domain.RollItem, len(rows))
	for key, row := range rows {
		f := strings.Split(row, ":")
		if len(f) != 4 {
			return nil, "mismatch"
		}
		delta, parseErr := strconv.Atoi(f[3])
		if parseErr != nil {
			return nil, domain.Invalid
		}
		items[key] = domain.RollItem{Book: f[0], Agreement: f[1], Line: f[2], Delta: delta}
	}
	return items, ""
}

func (p peers) Origin(agreement string) (domain.Source, domain.Failure) {
	f, err := p.read("recognition", "origin", agreement, 6)
	if err != "" {
		return domain.Source{}, err
	}
	return domain.Source{Kind: f[1], Key: f[2]}, ""
}
