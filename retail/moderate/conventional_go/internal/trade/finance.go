package trade

type Terms struct {
	Currency             string
	Limit, Days, TaxRate int
	Frozen               bool
}
type Offer struct {
	Customer, Order, Status string
	Net, Tax, Until, Rate   int
}
type Invoice struct {
	Customer                 string
	Open, Due, Notices, Last int
	Disputed, Written        bool
}
type Receipt struct {
	Customer           string
	Free, Rate, Amount int
}
type Allocation struct {
	Invoice, Receipt   string
	Amount, Debt, Cash int
	Reversed           bool
}
type Entry struct {
	Action, Key                                        string
	Day, Debtors, Bank, Holding, Income, Tax, FX, Loss int
}
type Finance struct {
	Terms         map[string]Terms      `json:",omitempty"`
	Rates         map[string]int        `json:",omitempty"`
	Offers        map[string]Offer      `json:",omitempty"`
	Invoices      map[string]Invoice    `json:",omitempty"`
	Receipts      map[string]Receipt    `json:",omitempty"`
	Allocations   map[string]Allocation `json:",omitempty"`
	Statements    map[string]string     `json:",omitempty"`
	Journal       []Entry               `json:",omitempty"`
	ClosedThrough int                   `json:",omitempty"`
}
