package commerce

import (
	"maps"
	"orders/internal/mandates"
	"orders/internal/sourcing"
	"orders/internal/spares"
	"orders/internal/trade"
	"orders/internal/treasury"
)

type enterprise struct {
	mandates  *mandates.Register
	suppliers *sourcing.Office
	shop      *spares.Workshop
	exports   *treasury.Register
	audits    map[string]trade.Snapshot
}

func newEnterprise(n *spares.Network) *enterprise {
	return &enterprise{
		mandates: mandates.Open(), suppliers: sourcing.Open(), shop: n.Workshop(),
		exports: treasury.Open(), audits: make(map[string]trade.Snapshot),
	}
}

// A cross-context audit is a point-in-time projection. Only debt is global.
func (d *Desk) audit(key, site string) string {
	if key == "" {
		return "invalid"
	}
	if _, exists := d.audits[key]; exists {
		return "duplicate"
	}
	committed := d.suppliers.Committed(func(policy string) bool {
		p, _, _ := d.spares.Requirement(policy)
		return p.Site == site
	})
	exported, pending := d.exports.Totals(site)
	d.audits[key] = trade.Snapshot{
		Site: site, Day: d.day, Stock: d.spares.StockValue(site), Committed: committed,
		WIP: d.shop.InProgress(site), Exported: exported, Pending: pending, Debt: d.books.Debt(),
	}
	return "ok"
}

func (d *Desk) enterpriseReport() trade.Enterprise {
	r := trade.Enterprise{
		Grants: make(map[string]trade.Grant), Vendors: make(map[string]trade.Vendor),
		Contracts: make(map[string]trade.Contract), Parts: make(map[string]trade.Part),
		Jobs: make(map[string]trade.Job), Traces: make(map[string]trade.Trace),
		Batches: make(map[string]trade.Batch), Messages: make(map[string]trade.Message),
		Snapshots: maps.Clone(d.audits),
	}
	for k, v := range d.mandates.Snapshot() {
		r.Grants[k] = trade.Grant(v)
	}
	vendors, contracts := d.suppliers.Snapshot()
	for k, v := range vendors {
		r.Vendors[k] = trade.Vendor(v)
	}
	for k, v := range contracts {
		r.Contracts[k] = trade.Contract(v)
	}
	parts, jobs, traces := d.shop.Snapshot()
	for k, v := range parts {
		r.Parts[k] = trade.Part(v)
	}
	for k, v := range jobs {
		r.Jobs[k] = trade.Job{
			Site: v.Site, SKU: v.SKU, Planner: v.Planner, Operator: v.Operator, Output: v.Output,
			Status: v.Status, Lines: pickedLines(v.Lines), Units: v.Units, Due: v.Due, Value: v.Value,
		}
	}
	for k, v := range traces {
		r.Traces[k] = trade.Trace(v)
	}
	batches, messages := d.exports.Snapshot()
	for k, v := range batches {
		r.Batches[k] = trade.Batch(v)
	}
	for k, v := range messages {
		r.Messages[k] = trade.Message(v)
	}
	return r
}
