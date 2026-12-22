package transit

import (
	"fmt"
	"network/wire"
)

func identifier(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func (r register) project(c wire.Command) (wire.Result, bool) {
	row := func(format string, fields ...any) (wire.Result, bool) {
		return wire.Result{Code: "ok", Rows: map[string]string{c.ID: fmt.Sprintf(format, fields...)}}, true
	}
	switch c.Op {
	case "batch":
		if b := r.Batches[c.ID]; b != nil {
			return row("%s:%s:%s:%s:%d:%s:%s:%s:%s:%d:%d", b.Delivery, b.Item, b.SKU, b.Site, b.Units, b.Status, identifier(b.Declaration), identifier(b.Importer), identifier(b.Origin), b.Usage.Held, b.Usage.Sent)
		}
	case "authority":
		if l := r.Licenses[c.ID]; l != nil {
			return row("%s:%s:%d:%d:%s:%d:%d", l.Destination, l.SKU, l.Expiry, l.Quota, l.Status, l.Usage.Held, l.Usage.Sent)
		}
	case "shipment":
		if s := r.Shipments[c.ID]; s != nil {
			value := fmt.Sprintf("%s:%s:%d:%s:%s:%d:%s", s.Batch, s.License, s.Units, s.Sender, identifier(s.Carrier), s.Day, s.Status)
			if c.Version != 1 {
				value += fmt.Sprintf(":%d:%d", s.Proof.Day, s.Proof.Received)
			}
			return row("%s", value)
		}
	case "loss":
		if s := r.Shipments[c.ID]; s != nil {
			return row("%s:%d:%d:%d:%d", identifier(s.Proof.Receiver), s.missing(), s.Proof.Price, s.exposure(), s.Proof.Settlement)
		}
	case "arrivals":
		if r.Carriers[c.ID] != nil {
			rows := map[string]string{}
			for id, s := range r.Shipments {
				if s.Carrier == c.ID && s.Proof.Day != 0 {
					rows[id] = fmt.Sprintf("%d:%d:%d:%d", s.Proof.Day, s.Proof.Day-s.Day, s.Proof.Received, s.missing())
				}
			}
			return wire.Result{Code: "ok", Rows: rows}, true
		}
	default:
		return wire.Result{}, false
	}
	return wire.Result{Code: "missing"}, true
}
