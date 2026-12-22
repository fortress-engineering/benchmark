// Package transit controls distribution rights and shipment custody.
package transit

import (
	"network/group/border/internal/snapshot"
	"network/wire"
)

const schema = "transit/1"

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	r := openRegister()
	snapshot.Restore(previous, schema, &r)
	if result, read := r.project(c); read {
		return previous, result
	}
	if err := r.execute(c, peers{call}); err != "" {
		return previous, wire.Result{Code: err}
	}
	return snapshot.Store(schema, r), wire.Result{Code: "ok"}
}

func (r *register) execute(c wire.Command, p peers) string {
	switch c.Op {
	case "advance":
		return r.advance(c.Day)
	case "register":
		return r.registerDelivery(c.ID, c.Ref, c.SKU, c.Site, c.Units, p)
	case "validate":
		return r.Batches[c.ID].validate(p)
	case "admit":
		return r.Batches[c.ID].admit(p)
	case "void":
		return r.Batches[c.ID].void()
	case "license":
		return r.issue(c.ID, c.Kind, c.SKU, c.Day, c.Units)
	case "revoke":
		return r.Licenses[c.ID].revoke()
	case "carrier":
		return r.enroll(c.ID, c.Actor, c.Amount)
	case "ground", "restore":
		return r.Carriers[c.ID].restore(c.Op == "restore")
	case "book":
		return r.book(c.ID, c.Ref, c.Key, c.Units, c.Actor)
	case "assign":
		return r.assign(c.ID, c.Ref, c.Day)
	case "unassign", "approve", "reserve", "cancel", "recall", "release", "depart", "dispatch", "receive", "survey", "recover", "settle":
		s := r.Shipments[c.ID]
		if s == nil {
			return "missing"
		}
		rights := rights{r.Batches[s.Batch], r.Licenses[s.License]}
		carrier := r.Carriers[s.Carrier]
		switch c.Op {
		case "unassign":
			return s.unassign()
		case "approve":
			return s.approve(r.Today, rights.license, carrier, c.Ref, c.Site, c.Actor, p)
		case "reserve":
			return s.reserve(rights.batch, p)
		case "cancel":
			return s.cancel(rights)
		case "recall":
			return s.recall()
		case "release":
			return s.release(rights, p)
		case "depart":
			return s.depart()
		case "dispatch":
			return s.dispatch(rights, p)
		case "receive":
			return s.receive(carrier, c.Actor, c.Units, r.Today)
		case "survey":
			return s.survey(carrier, c.Actor, c.Amount)
		case "recover":
			return s.recover(c.Units)
		case "settle":
			return s.settle(c.Amount)
		}
	}
	return "unknown"
}
