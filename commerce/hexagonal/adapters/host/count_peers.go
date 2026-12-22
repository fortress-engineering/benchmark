package host

import (
	"strconv"
	"strings"

	"network/application"
	"network/count"
	"network/wire"
)

type countWarehouse struct{ call wire.Call }

func (w countWarehouse) Stock(site, sku string) (count.Stock, application.Status) {
	result := w.call("warehouse", wire.Command{Op: "stock", Site: site, SKU: sku})
	if s := outcome(result); s != application.OK {
		return count.Stock{}, s
	}
	fields := strings.Split(result.Rows[sku], ":")
	if len(fields) != 6 {
		return count.Stock{}, application.Disputed
	}
	saleable, e1 := strconv.Atoi(fields[0])
	reserved, e2 := strconv.Atoi(fields[1])
	if e1 != nil || e2 != nil || (fields[5] != "open" && fields[5] != "frozen") {
		return count.Stock{}, application.Disputed
	}
	return count.Stock{Saleable: saleable, Reserved: reserved, Open: fields[5] == "open"}, application.OK
}

func (w countWarehouse) Adjust(a count.Adjustment) application.Status {
	return outcome(w.call("warehouse", wire.Command{Op: "adjust", ID: a.Sheet, Site: a.Site, SKU: a.SKU,
		Units: a.After, Amount: a.Before, Tax: a.Reserved, Actor: a.Supervisor}))
}
