package customs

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

func (o office) project(c wire.Command) (wire.Result, bool) {
	row := func(format string, fields ...any) (wire.Result, bool) {
		return wire.Result{Code: "ok", Rows: map[string]string{c.ID: fmt.Sprintf(format, fields...)}}, true
	}
	switch c.Op {
	case "identity":
		if a := o.Importers[c.ID]; a != nil {
			return row("%s:%s:%s:%s", a.Unit, a.Company, a.Broker, a.Status)
		}
	case "coverage":
		if b := o.Bonds[c.ID]; b != nil {
			return row("%s:%d:%d:%d", b.Importer, b.Limit, b.Expiry, b.Exposure)
		}
	case "quote":
		a, err := o.Tariffs.quote(c.SKU, c.Kind, c.Amount, o.Today)
		if err != "" {
			return wire.Result{Code: err}, true
		}
		return row("%s:%d:%d:%d", a.Schedule, a.Duty, a.VAT, a.tax())
	case "declaration":
		if d := o.Declarations[c.ID]; d != nil {
			return row("%s:%s:%s:%s:%s:%d:%d:%d:%d", d.Importer, d.Site, d.Origin, d.Status, identifier(d.Bond), d.Duty, d.VAT, d.Paid, d.Penalty)
		}
	case "item":
		if d, i := o.findItem(c.ID); i != nil {
			a := i.Assessment
			value := fmt.Sprintf("%s:%s:%d:%d:%s:%s:%d:%d", d.ID, i.SKU, i.Units, i.Value, i.Status, identifier(a.Schedule), a.Duty, a.VAT)
			if c.Version != 1 {
				value += fmt.Sprintf(":%d:%d", i.Released, i.Reserved)
			}
			return row("%s", value)
		}
	case "payment":
		if p, ok := o.Payments[c.ID]; ok {
			return row("%s:%s:%d:%s", p.Declaration, p.Wire, p.Amount, p.Actor)
		}
	case "delivery":
		if _, i, r := o.findDelivery(c.ID); r != nil {
			return row("%s:%d:%s", i.ID, r.Units, r.Status)
		}
	case "summary":
		if o.Importers[c.ID] != nil {
			return wire.Result{Code: "ok", Rows: o.summary(c.ID)}, true
		}
	default:
		return wire.Result{}, false
	}
	return wire.Result{Code: "missing"}, true
}

func (o office) summary(account string) map[string]string {
	type totals struct{ duty, vat, penalty, paid, outstanding, released int }
	sites := map[string]totals{}
	for _, d := range o.Declarations {
		if d.Importer != account || d.Status == "withdrawn" {
			continue
		}
		s := sites[d.Site]
		s.duty += d.Duty
		s.vat += d.VAT
		s.penalty += d.Penalty
		s.paid += d.Paid
		s.outstanding += d.balance()
		for _, i := range d.Items {
			s.released += i.Released
		}
		sites[d.Site] = s
	}
	rows := map[string]string{}
	for site, s := range sites {
		rows[site] = fmt.Sprintf("%d:%d:%d:%d:%d:%d", s.duty, s.vat, s.penalty, s.paid, s.outstanding, s.released)
	}
	return rows
}
