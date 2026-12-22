package forms

type Inspection struct {
	Inspector          string
	Damaged, Recovered int
}
type Network struct {
	Budgets     map[string]int        `json:",omitempty"`
	Languages   map[string]string     `json:",omitempty"`
	Inspections map[string]Inspection `json:",omitempty"`
}
