package host

import (
	"strconv"
	"strings"

	"network/application"
	"network/ledger"
	"network/wire"
)

type ledgerPeers struct{ call wire.Call }

func (p ledgerPeers) evidence(service, op, id string, width int) ([]string, application.Status) {
	result := p.call(service, wire.Command{Op: op, ID: id})
	if s := outcome(result); s != application.OK {
		return nil, s
	}
	fields := strings.Split(result.Rows[id], ":")
	if len(fields) != width {
		return nil, application.Disputed
	}
	return fields, application.OK
}

func evidenceAmount(field string) (int, application.Status) {
	value, err := strconv.Atoi(field)
	if err != nil {
		return 0, application.Disputed
	}
	return value, application.OK
}

func (p ledgerPeers) BuildCost(id string) (int, int, application.Status) {
	f, s := p.evidence("plant", "entry", id, 7)
	if s != application.OK {
		return 0, 0, s
	}
	materials, s := evidenceAmount(f[5])
	if s != application.OK {
		return 0, 0, s
	}
	labor, s := evidenceAmount(f[6])
	return materials, labor, s
}

func (p ledgerPeers) SaleBase(id string) (int, application.Status) {
	f, s := p.evidence("sales", "receivable", id, 9)
	if s != application.OK {
		return 0, s
	}
	return evidenceAmount(f[3])
}

func (p ledgerPeers) ServiceTotal(id string) (int, application.Status) {
	f, s := p.evidence("service", "invoice", id, 6)
	if s != application.OK {
		return 0, s
	}
	return evidenceAmount(f[0])
}

func (p ledgerPeers) Transfer(id string) (ledger.Payment, application.Status) {
	f, s := p.evidence("merchant", "payment", id, 9)
	if s != application.OK {
		return ledger.Payment{}, s
	}
	amount, s := evidenceAmount(f[2])
	return ledger.Payment{Kind: f[0], Status: f[4], Amount: amount}, s
}
