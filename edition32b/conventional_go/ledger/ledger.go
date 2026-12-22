// Package ledger owns the corporate books and their command boundary.
package ledger

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"network/wire"
)

type books struct {
	Period        int
	Accounts      map[string]*account
	Centers       map[string]*center
	Mandates      map[string]*mandate
	Journals      map[string]*journal
	Lines         map[string]*line
	WeightIDs     map[string]bool
	Templates     map[string]weights
	Distributions map[string]map[string]int
	Statements    map[int]statement
}

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	b := books{
		Period:        1,
		Accounts:      make(map[string]*account),
		Centers:       make(map[string]*center),
		Mandates:      make(map[string]*mandate),
		Journals:      make(map[string]*journal),
		Lines:         make(map[string]*line),
		WeightIDs:     make(map[string]bool),
		Templates:     make(map[string]weights),
		Distributions: make(map[string]map[string]int),
		Statements:    make(map[int]statement),
	}
	if previous != nil {
		if err := json.Unmarshal(previous, &b); err != nil {
			panic(err)
		}
	}
	r := b.execute(c, call)
	if r.Code != "ok" || r.Rows != nil {
		return previous, r
	}
	next, err := json.Marshal(&b)
	if err != nil {
		panic(err)
	}
	return next, r
}

func (b *books) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "group", "account":
		return b.createAccount(c)
	case "freeze", "restore":
		return b.changeFreeze(c)
	case "center", "allowance", "budget":
		return b.center(c)
	case "grant", "revoke":
		return b.mandate(c)
	case "journal":
		return b.start(c)
	case "line":
		return b.addLine(c)
	case "redact", "detail":
		return b.line(c)
	case "weights":
		return b.weight(c)
	case "distribute":
		return b.distribute(c)
	case "split":
		shares := b.Distributions[c.ID]
		if shares == nil {
			return result("missing")
		}
		return amounts(shares)
	case "correction", "reverse":
		return b.adjust(c)
	case "trial", "historical":
		return b.trial(c)
	case "close":
		return b.close(c)
	case "income":
		return b.income(c.Day)
	case "preview", "submit", "void", "approve", "status", "attach", "source", "chain":
		return b.onJournal(c, call)
	default:
		return result("unknown")
	}
}

func result(code string) wire.Result { return wire.Result{Code: code} }

func row(id string, values ...any) wire.Result {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = fmt.Sprint(v)
		if parts[i] == "" {
			parts[i] = "-"
		}
	}
	return wire.Result{Code: "ok", Rows: map[string]string{id: strings.Join(parts, ":")}}
}

func amounts(values map[string]int) wire.Result {
	rows := make(map[string]string, len(values))
	for id, value := range values {
		rows[id] = strconv.Itoa(value)
	}
	return wire.Result{Code: "ok", Rows: rows}
}
