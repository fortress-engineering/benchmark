package usecase

import "orders/internal/trade"
import "orders/internal/entity"
import "orders/internal/forms"

type Command struct {
	Work                                  trade.Input
	Language                              string
	PO, Supplier, Lot, Bill               string
	Amount                                int
	Case, Actor, Role, Currency           string
	Points                                int
	Country, Region, Book, Locale, Parcel string
	Day                                   int
	Failed                                bool
	Op, ID, Customer, SKU                 string
	Price, Units                          int
	Active, Declined                      bool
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
	Operations
}

func Empty() State {
	return State{map[string]Product{}, map[string]bool{}, map[string]Order{}, []Event{}, 0, Operations{}}
}

type Notice struct {
	Customer string
	Attempts int
	Status   string
}

type Operations struct {
	Warranties map[string]entity.Warranty `json:",omitempty"`
	trade.Finance
	trade.Logistics
	trade.Enterprise
	forms.Network
	forms.Supply
	forms.Support
	forms.Dispatch
	Day           int               `json:",omitempty"`
	Deadlines     map[string]int    `json:",omitempty"`
	Holds         map[string]bool   `json:",omitempty"`
	Subscriptions map[string]bool   `json:",omitempty"`
	Notices       map[string]Notice `json:",omitempty"`
}
