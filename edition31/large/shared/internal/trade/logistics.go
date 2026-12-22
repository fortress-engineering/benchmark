package trade

type Depot struct {
	Limit  int
	Paused bool
}
type Bin struct {
	Site, SKU, Batch            string
	OnHand, Held, Cost, Expires int
	Blocked                     bool
}
type Count struct {
	Bin, Actor         string
	Before, After, Day int
}
type Move struct {
	Bin, To, Child, Status string
	Units                  int
}
type Line struct {
	Bin         string
	Units, Cost int
}
type Pick struct {
	Warranty, Site, Status string
	Lines                  []Line
	Value, SentDay         int
}
type RMA struct{ Pick, Status string }
type Recall struct {
	Batch string
	Picks []string
	Units int
}
type Policy struct {
	Site, SKU     string
	Floor, Target int
}
type Forecast struct{ Day, Demand, Available, Need, Version int }
type Logistics struct {
	Depots    map[string]Depot    `json:",omitempty"`
	Bins      map[string]Bin      `json:",omitempty"`
	Counts    []Count             `json:",omitempty"`
	Moves     map[string]Move     `json:",omitempty"`
	Picks     map[string]Pick     `json:",omitempty"`
	RMAs      map[string]RMA      `json:",omitempty"`
	Recalls   map[string]Recall   `json:",omitempty"`
	Policies  map[string]Policy   `json:",omitempty"`
	Forecasts map[string]Forecast `json:",omitempty"`
}
