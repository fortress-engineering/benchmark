package adapter

import (
	"network/internal/application"
	"network/internal/domain"
	"network/wire"
	"strconv"
	"strings"
)

func (g gateway) Observe(site, sku string) (application.StockObservation, domain.Fault) {
	rows, f := g.request("warehouse", wire.Command{Op: "stock", Site: site, SKU: sku})
	var stock application.StockObservation
	if f != "" {
		return stock, f
	}
	parts := strings.Split(rows[sku], ":")
	if len(parts) != 6 {
		return stock, domain.Disputed
	}
	saleable, e1 := strconv.Atoi(parts[0])
	reserved, e2 := strconv.Atoi(parts[1])
	space, e3 := strconv.Atoi(parts[4])
	if e1 != nil || e2 != nil || e3 != nil {
		return stock, domain.Disputed
	}
	return application.StockObservation{Free: saleable - reserved, Capacity: space, Frozen: parts[5] == "frozen"}, ""
}

// Only this office can originate purchases and payouts in this namespace.
const supplyPrefix = "P:"

func (g gateway) Receive(id, site, sku string, units int) domain.Fault {
	_, f := g.request("warehouse", wire.Command{Op: "receive", ID: supplyPrefix + id, Site: site, SKU: sku, Units: units})
	return f
}

func (g gateway) Payout(id string, amount int, actor string) domain.Fault {
	_, f := g.request("merchant", wire.Command{Op: "payout", ID: supplyPrefix + id, Amount: amount, Actor: actor})
	return f
}

func (g gateway) Payment(id string) (domain.PaymentEvidence, domain.Fault) {
	key := supplyPrefix + id
	rows, f := g.request("merchant", wire.Command{Op: "payment", ID: key})
	if f != "" {
		return domain.PaymentEvidence{}, f
	}
	parts := strings.Split(rows[key], ":")
	if len(parts) != 9 {
		return domain.PaymentEvidence{}, domain.Disputed
	}
	amount, err := strconv.Atoi(parts[2])
	if err != nil {
		return domain.PaymentEvidence{}, domain.Disputed
	}
	return domain.PaymentEvidence{Kind: parts[0], Amount: amount, Status: parts[4], Originator: parts[5]}, ""
}
