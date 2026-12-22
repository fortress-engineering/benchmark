package wire

// Protected identifiers can be observed by other authorities, but only
// their issuer may create, release or repurpose the corresponding intent.
var issuers = map[string]string{
	"P:": "supply", "S~": "sales", "R~": "service", "M~": "plant",
	"W~": "fleet", "U~": "subscription", "Q~": "assurance", "L~": "rental",
}
var protected = map[string][]string{
	"warehouse.receive": {"P:", "M~", "W~"},
	"merchant.order":    {"S~"},
	"merchant.fund":     {"U~", "L~"},
}

func forbidden(e envelope, origin string) bool {
	if e.Service == "warehouse" && e.Op == "adjust" {
		return origin != "count"
	}
	if e.Service == "warehouse" && e.Op == "dock" {
		return origin != "merchant"
	}
	if e.Service == "bank" && e.Op == "send" {
		return origin != "merchant"
	}
	if e.Service == "carrier" && e.Op == "book" {
		if len(e.ID) >= 2 {
			switch e.ID[:2] {
			case "S~":
				return origin != "sales"
			case "R~":
				return origin != "service"
			}
		}
		return origin != "merchant"
	}
	if len(e.ID) < 2 {
		return false
	}
	var prefixes []string
	switch e.Service {
	case "warehouse":
		switch e.Op {
		case "reserve", "cancel", "dispatch":
			prefixes = []string{"S~", "R~", "M~", "W~", "Q~", "L~"}
		}
	case "merchant":
		switch e.Op {
		case "payout", "refund", "void", "reverse":
			prefixes = []string{"P:", "Q~"}
		}
	}
	if prefixes == nil {
		prefixes = protected[e.Service+"."+e.Op]
	}
	for _, p := range prefixes {
		if e.ID[:2] == p {
			return origin != issuers[p]
		}
	}
	return false
}
