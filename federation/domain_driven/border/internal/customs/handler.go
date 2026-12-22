// Package customs owns declarations from broker registration to final receipt.
package customs

import (
	"network/group/border/internal/snapshot"
	"network/wire"
)

const schema = "customs/1"

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	office := openOffice()
	snapshot.Restore(previous, schema, &office)
	if r, read := office.project(c); read {
		return previous, r
	}
	if err := office.execute(c, peers{call}); err != "" {
		return previous, wire.Result{Code: err}
	}
	return snapshot.Store(schema, office), wire.Result{Code: "ok"}
}

func (o *office) execute(c wire.Command, p peers) string {
	switch c.Op {
	case "advance":
		return o.advance(c.Day)
	case "importer":
		return o.register(c.ID, c.Ref, c.Actor, p)
	case "suspend", "license":
		return o.Importers[c.ID].license(c.Op == "license")
	case "tariff":
		return o.Tariffs.publish(schedule{c.ID, c.SKU, c.Kind, c.Amount, c.Tax, c.Day}, o.Today)
	case "ban", "lift":
		return o.Tariffs.prohibit(c.ID, c.Op == "ban")
	case "bond":
		return o.underwrite(c.ID, c.Ref, c.Amount, c.Day)
	case "manifest":
		return o.manifest(c.ID, c.Ref, c.Site, c.Kind, c.Actor)
	case "goods":
		if _, existing := o.findItem(c.ID); existing != nil {
			return "duplicate"
		}
		return o.Declarations[c.Ref].list(c.ID, c.SKU, c.Units, c.Amount)
	case "remove":
		d, i := o.findItem(c.ID)
		return d.remove(i)
	case "file":
		return o.file(c.ID, c.Key)
	case "withdraw":
		return o.Declarations[c.ID].withdraw(o.Bonds)
	case "concede":
		return o.Declarations[c.ID].concede()
	case "inspect", "appeal", "decide", "authorize":
		d := o.Declarations[c.ID]
		if d == nil {
			return "missing"
		}
		a := o.Importers[d.Importer]
		switch c.Op {
		case "inspect":
			return d.inspect(a.Broker, c.Actor, c.Kind, c.Amount)
		case "appeal":
			return d.appeal(a.Broker, c.Actor)
		case "decide":
			return d.decide(a.Broker, c.Actor, c.Amount)
		case "authorize":
			return d.authorize(a, o.Bonds[d.Bond], c.Key, c.Actor, p)
		}
	case "remit":
		return o.remit(c.ID, payment{c.Ref, c.Key, c.Amount, c.Actor}, p)
	case "permit":
		if _, _, existing := o.findDelivery(c.ID); existing != nil {
			return "duplicate"
		}
		_, i := o.findItem(c.Ref)
		return i.permit(c.ID, c.Units)
	case "retract", "consign", "unload":
		d, i, r := o.findDelivery(c.ID)
		if r == nil {
			return "missing"
		}
		switch c.Op {
		case "retract":
			return i.retract(r)
		case "consign":
			return r.consign()
		case "unload":
			return i.unload(r, c.ID, d.Site, p)
		}
	case "finish":
		return o.Declarations[c.ID].finish()
	}
	return "unknown"
}
