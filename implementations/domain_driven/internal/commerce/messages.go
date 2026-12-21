package commerce

type Command struct {
	Op, ID, Customer, SKU string
	Price, Units          int
	Active, Declined      bool
}

type Order struct {
	Customer, SKU string
	Units, Total  int
	Status        string
}

type Product struct{ Price, Stock int }
type Event struct {
	ID, Action string
	Amount     int
}
type State struct {
	Products  map[string]Product
	Customers map[string]bool
	Orders    map[string]Order
	History   []Event
	Revenue   int
}

func Empty() State {
	return State{map[string]Product{}, map[string]bool{}, map[string]Order{}, []Event{}, 0}
}
