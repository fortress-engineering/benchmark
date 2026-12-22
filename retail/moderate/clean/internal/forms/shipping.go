// Package forms contains the contract values of the merchant's external records.
package forms

type Address struct{ Country, Region, Label, Area string }
type Parcel struct {
	ID    string
	Units int
}
type Dispatch struct {
	Routes  map[string]Address `json:",omitempty"`
	Parcels map[string]Parcel  `json:",omitempty"`
}
