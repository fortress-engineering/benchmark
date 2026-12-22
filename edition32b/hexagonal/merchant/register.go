package merchant

// Register is the merchant transaction boundary. Historical facts are keyed
// separately from unique indexes (label and statement per reference).
type Register struct {
	Orders    map[string]*Order
	Returns   map[string]*Return
	Shipments map[string]*Shipment
	Labels    map[string]string
	Deposits  map[string]int
	Transfers map[string]*Transfer
	Balance
	Lines       map[string]*Line
	Statements  map[string]string
	Books       map[int]Statement
	Amendments  map[string]Amendment
	Adjustments map[string]int
}

func New() *Register {
	return &Register{
		Orders:      make(map[string]*Order),
		Returns:     make(map[string]*Return),
		Shipments:   make(map[string]*Shipment),
		Labels:      make(map[string]string),
		Deposits:    make(map[string]int),
		Transfers:   make(map[string]*Transfer),
		Balance:     Balance{Period: 1},
		Lines:       make(map[string]*Line),
		Statements:  make(map[string]string),
		Books:       make(map[int]Statement),
		Amendments:  make(map[string]Amendment),
		Adjustments: make(map[string]int),
	}
}
